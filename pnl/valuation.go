package pnl

import (
	"fmt"
	"math"
	"sync"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

type cleanMarket struct {
	spot          float64
	asOfTimestamp int64
	riskFreeRate  float64
	dividendYield float64
}

func copyLeg(in PnLLeg) PnLLeg {
	out := in
	if in.ImpliedVolatility != nil {
		v := *in.ImpliedVolatility
		out.ImpliedVolatility = &v
	}
	if in.Multiplier != nil {
		v := *in.Multiplier
		out.Multiplier = &v
	}
	return out
}

func sensitivities(pnlFn func(spot float64) (float64, error), spot float64) (PnLScenarioSensitivities, error) {
	bump := math.Max(spot, 1) * 1e-4
	mid, err := pnlFn(spot)
	if err != nil {
		return PnLScenarioSensitivities{}, err
	}
	if spot >= bump {
		up, err := pnlFn(spot + bump)
		if err != nil {
			return PnLScenarioSensitivities{}, err
		}
		down, err := pnlFn(spot - bump)
		if err != nil {
			return PnLScenarioSensitivities{}, err
		}
		return PnLScenarioSensitivities{
			Delta: (up - down) / (2 * bump),
			Gamma: (up - 2*mid + down) / (bump * bump),
			Bump:  bump,
		}, nil
	}
	one, err := pnlFn(spot + bump)
	if err != nil {
		return PnLScenarioSensitivities{}, err
	}
	two, err := pnlFn(spot + 2*bump)
	if err != nil {
		return PnLScenarioSensitivities{}, err
	}
	return PnLScenarioSensitivities{
		Delta: (4*one - 3*mid - two) / (2 * bump),
		Gamma: (mid - 2*one + two) / (bump * bump),
		Bump:  bump,
	}, nil
}

func edgeGreeks(leg PnLLeg, spot, ds, dk, t, r, q float64) PnLGreeks {
	sign := 1.0
	if leg.OptionType == floe.Put {
		sign = -1.0
	}
	diff := sign * (spot*ds - dk)
	weight := 0.0
	if diff == 0 {
		weight = 0.5
	} else if diff > 0 {
		weight = 1.0
	}
	theta := 0.0
	if t != 0 {
		theta = (sign * weight * (q*spot*ds - r*dk)) / floe.DaysPerYear
	}
	return PnLGreeks{
		Delta: sign * ds * weight,
		Gamma: 0,
		Vega:  0,
		Theta: theta,
		Rho:   sign * weight * t * dk * 0.01,
	}
}

type preparedLeg struct {
	leg        PnLLeg
	units      float64
	volatility func(scenario PnLScenario, evalTime float64, timeToExpiry float64) (resolvedVol, error)
}

type compiledSlice struct {
	evalTime float64
	metadata PnLScenarioMetadata
	pnl      func(spot float64) (float64, error)
	point    func(spot float64, flags PnLOutputOptions) (PnLPoint, error)
}

type valuation struct {
	id             string
	symbol         string
	market         cleanMarket
	earliest       *int64
	strikes        []float64
	horizon        PnLHorizon
	totalEntryCost float64
	fees           float64
	legs           []preparedLeg
	rawLegs        []PnLLeg
	book           smileBook
	exactOnce      sync.Once
	exactVal       *exactPayoff
}

func (v *valuation) exactPayoff() *exactPayoff {
	v.exactOnce.Do(func() {
		v.exactVal = expirationPayoff(v.rawLegs, v.fees)
	})
	return v.exactVal
}

func prepareValuation(position PnLPosition, input PnLMarketContext) (*valuation, error) {
	spot, err := finite(input.Spot, "reference spot", 0)
	if err != nil {
		return nil, err
	}
	if _, err := finite(float64(input.AsOfTimestamp), "reference time", -math.Inf(1)); err != nil {
		return nil, err
	}
	r, err := finite(input.RiskFreeRate, "interest rate", -math.Inf(1))
	if err != nil {
		return nil, err
	}
	q, err := finite(input.DividendYield, "dividend yield", -math.Inf(1))
	if err != nil {
		return nil, err
	}
	market := cleanMarket{
		spot:          spot,
		asOfTimestamp: input.AsOfTimestamp,
		riskFreeRate:  r,
		dividendYield: q,
	}

	fees, err := finite(position.Fees, "fees", 0)
	if err != nil {
		return nil, err
	}
	if len(position.Legs) == 0 {
		return nil, fmt.Errorf("Position requires legs")
	}

	book, err := indexSmiles(input.IVSurfaces, market.asOfTimestamp)
	if err != nil {
		return nil, err
	}

	legs := make([]preparedLeg, len(position.Legs))
	rawLegs := make([]PnLLeg, len(position.Legs))
	var optionStrikes []float64
	var optionExpiries []int64
	totalEntryCost := 0.0

	for i, inputLeg := range position.Legs {
		leg := copyLeg(inputLeg)
		if _, err := finite(leg.EntryPrice, "entry price", 0); err != nil {
			return nil, err
		}
		if _, err := finite(leg.Quantity, "quantity", -math.Inf(1)); err != nil {
			return nil, err
		}
		if leg.Quantity == 0 {
			return nil, fmt.Errorf("Zero quantity leg")
		}
		if leg.Type == LegTypeStock {
			legs[i] = preparedLeg{leg: leg, units: leg.Quantity}
			rawLegs[i] = leg
			totalEntryCost += leg.Quantity * leg.EntryPrice
			continue
		}
		if leg.Type != LegTypeOption || (leg.OptionType != floe.Call && leg.OptionType != floe.Put) {
			return nil, fmt.Errorf("Invalid leg type")
		}
		if _, err := finite(leg.Strike, "strike", minPositiveFloat); err != nil {
			return nil, err
		}
		if leg.ExpirationTimestamp < market.asOfTimestamp {
			return nil, fmt.Errorf("Invalid expiration")
		}
		if leg.ImpliedVolatility != nil {
			if _, err := finite(*leg.ImpliedVolatility, "leg IV", 0); err != nil {
				return nil, err
			}
		}
		mult := 100.0
		if leg.Multiplier != nil {
			m, err := finite(*leg.Multiplier, "multiplier", minPositiveFloat)
			if err != nil {
				return nil, err
			}
			mult = m
		}
		units := leg.Quantity * mult
		legs[i] = preparedLeg{
			leg:        leg,
			units:      units,
			volatility: prepareVolatility(leg, market, book),
		}
		rawLegs[i] = leg
		optionStrikes = append(optionStrikes, leg.Strike)
		optionExpiries = append(optionExpiries, leg.ExpirationTimestamp)
		totalEntryCost += units * leg.EntryPrice
	}

	strikes := sortedUnique(optionStrikes)
	expiries := sortedUniqueInt64(optionExpiries)
	var earliest *int64
	if len(expiries) > 0 {
		e := expiries[0]
		earliest = &e
	}
	horizon := HorizonExpiration
	if len(expiries) > 1 {
		horizon = HorizonFrontExpiration
	} else if earliest == nil {
		horizon = HorizonStock
	}

	return &valuation{
		id:             position.ID,
		symbol:         position.Symbol,
		market:         market,
		earliest:       earliest,
		strikes:        strikes,
		horizon:        horizon,
		totalEntryCost: totalEntryCost,
		fees:           fees,
		legs:           legs,
		rawLegs:        rawLegs,
		book:           book,
	}, nil
}

func (v *valuation) compile(scenario PnLScenario, evalTimeOverride *float64) (*compiledSlice, error) {
	rawEval := float64(v.market.asOfTimestamp)
	if evalTimeOverride != nil {
		rawEval = *evalTimeOverride
	} else if scenario.EvaluationTimestamp != nil {
		rawEval = float64(*scenario.EvaluationTimestamp)
	}
	evalTime, err := finite(rawEval, "evaluation time", float64(v.market.asOfTimestamp))
	if err != nil {
		return nil, err
	}
	if v.earliest != nil && evalTime > float64(*v.earliest) {
		return nil, fmt.Errorf("Evaluation after earliest expiration")
	}
	if _, err := finite(scenario.VolatilityShift, "IV shift", -math.Inf(1)); err != nil {
		return nil, err
	}
	if scenario.VolatilityModel != nil {
		if err := validateModel(*scenario.VolatilityModel); err != nil {
			return nil, err
		}
	}

	var earliestCopy *int64
	var remainingYears *float64
	if v.earliest != nil {
		ec := *v.earliest
		earliestCopy = &ec
		rem := (float64(ec) - evalTime) / floe.MillisecondsPerYear
		remainingYears = &rem
	}

	volModelMeta := PnLVolatilityModel{Kind: ModelConstant}
	if scenario.VolatilityResolver != nil {
		volModelMeta = PnLVolatilityModel{Kind: ModelCustom}
	} else if scenario.VolatilityModel != nil {
		volModelMeta = *scenario.VolatilityModel
	}

	metadata := PnLScenarioMetadata{
		PositionID:          v.id,
		Symbol:              v.symbol,
		ReferenceSpot:       v.market.spot,
		ReferenceTimestamp:  v.market.asOfTimestamp,
		EvaluationTimestamp: int64(math.Round(evalTime)),
		EarliestExpiration:  earliestCopy,
		RemainingYears:      remainingYears,
		Horizon:             v.horizon,
		VolatilityShift:     scenario.VolatilityShift,
		VolatilityModel:     volModelMeta,
	}

	type compiledTerm struct {
		leg   PnLLeg
		units float64
		hasIV bool
		iv    resolvedVol
		t     float64
		sqrtT float64
		ds    float64
		dk    float64
		std   float64
		price func(s float64, sigma *float64) (float64, error)
	}

	terms := make([]compiledTerm, len(v.legs))
	for i, pl := range v.legs {
		leg := pl.leg
		t := 0.0
		if leg.Type == LegTypeOption {
			t = (float64(leg.ExpirationTimestamp) - evalTime) / floe.MillisecondsPerYear
		}
		var rv resolvedVol
		hasIV := false
		if t > 0 {
			var err error
			rv, err = pl.volatility(scenario, evalTime, t)
			if err != nil {
				return nil, err
			}
			hasIV = true
		}
		sqrtT := math.Sqrt(t)
		ds := math.Exp(-v.market.dividendYield * t)
		dk := 0.0
		if leg.Type == LegTypeOption {
			dk = leg.Strike * math.Exp(-v.market.riskFreeRate*t)
		}
		std := 0.0
		if hasIV && rv.constant != nil {
			std = (*rv.constant) * sqrtT
		}

		var priceFn func(s float64, sigma *float64) (float64, error)
		if leg.Type == LegTypeStock {
			priceFn = func(s float64, _ *float64) (float64, error) {
				return s, nil
			}
		} else if t == 0 {
			strike := leg.Strike
			optType := leg.OptionType
			priceFn = func(s float64, _ *float64) (float64, error) {
				return blackscholes.IntrinsicValue(s, strike, optType), nil
			}
		} else {
			optType := leg.OptionType
			bySpot := rv.bySpot
			priceFn = func(s float64, sigma *float64) (float64, error) {
				dev := std
				if bySpot != nil {
					var sig float64
					if sigma != nil {
						sig = *sigma
					} else {
						var err error
						sig, err = bySpot(s)
						if err != nil {
							return 0, err
						}
					}
					dev = sig * sqrtT
				}
				return blackscholes.DiscountedPrice(s*ds, dk, dev, optType)
			}
		}

		terms[i] = compiledTerm{
			leg:   leg,
			units: pl.units,
			hasIV: hasIV,
			iv:    rv,
			t:     t,
			sqrtT: sqrtT,
			ds:    ds,
			dk:    dk,
			std:   std,
			price: priceFn,
		}
	}

	pnlFn := func(spot float64) (float64, error) {
		sum := -v.fees
		for i := range terms {
			term := &terms[i]
			p, err := term.price(spot, nil)
			if err != nil {
				return 0, err
			}
			sum += term.units * (p - term.leg.EntryPrice)
		}
		return sum, nil
	}

	pointFn := func(spot float64, flags PnLOutputOptions) (PnLPoint, error) {
		res := PnLPoint{
			Spot:           spot,
			TotalEntryCost: v.totalEntryCost,
			PnL:            -v.fees,
			PositionValue:  0,
		}
		if flags.IncludeLegBreakdown {
			res.Legs = make([]PnLLegResult, 0, len(terms))
		}
		if flags.IncludeGreeks {
			res.Greeks = &PnLGreeks{}
		}

		for legIndex := range terms {
			term := &terms[legIndex]
			leg := term.leg
			units := term.units
			var ivPtr *float64
			if term.hasIV {
				if term.iv.constant != nil {
					ivVal := *term.iv.constant
					ivPtr = &ivVal
				} else if term.iv.bySpot != nil {
					ivVal, err := term.iv.bySpot(spot)
					if err != nil {
						return PnLPoint{}, err
					}
					ivPtr = &ivVal
				}
			}

			price, err := term.price(spot, ivPtr)
			if err != nil {
				return PnLPoint{}, err
			}
			val := units * price
			profit := units * (price - leg.EntryPrice)
			res.PnL += profit
			res.PositionValue += val

			if flags.IncludeLegBreakdown {
				var ttePtr *float64
				if leg.Type == LegTypeOption {
					tte := term.t
					ttePtr = &tte
				}
				var legIV *float64
				if ivPtr != nil {
					ivCopy := *ivPtr
					legIV = &ivCopy
				}
				res.Legs = append(res.Legs, PnLLegResult{
					LegIndex:          legIndex,
					LegID:             leg.ID,
					TheoreticalPrice:  price,
					PositionValue:     val,
					PnL:               profit,
					ImpliedVolatility: legIV,
					TimeToExpiry:      ttePtr,
				})
			}

			if res.Greeks != nil {
				if leg.Type == LegTypeStock {
					res.Greeks.Delta += units
				} else {
					var g PnLGreeks
					if term.t > 0 && ivPtr != nil && *ivPtr > 0 && spot > 0 {
						bsGreeks := blackscholes.CalculateGreeks(floe.BlackScholesParams{
							Spot:          spot,
							Strike:        leg.Strike,
							TimeToExpiry:  term.t,
							Volatility:    *ivPtr,
							RiskFreeRate:  v.market.riskFreeRate,
							DividendYield: v.market.dividendYield,
							OptionType:    leg.OptionType,
						})
						g = PnLGreeks{
							Delta: bsGreeks.Delta,
							Gamma: bsGreeks.Gamma,
							Theta: bsGreeks.Theta,
							Vega:  bsGreeks.Vega,
							Rho:   bsGreeks.Rho,
						}
					} else {
						g = edgeGreeks(leg, spot, term.ds, term.dk, term.t, v.market.riskFreeRate, v.market.dividendYield)
					}
					res.Greeks.Delta += units * g.Delta
					res.Greeks.Gamma += units * g.Gamma
					res.Greeks.Theta += units * g.Theta
					res.Greeks.Vega += units * g.Vega
					res.Greeks.Rho += units * g.Rho
				}
			}
		}

		if flags.IncludeGreeks {
			sens, err := sensitivities(pnlFn, spot)
			if err != nil {
				return PnLPoint{}, err
			}
			res.ScenarioSensitivities = &sens
		}

		return res, nil
	}

	return &compiledSlice{
		evalTime: evalTime,
		metadata: metadata,
		pnl:      pnlFn,
		point:    pointFn,
	}, nil
}

func (v *valuation) resolveSmile(legIndex int, strikes []float64, scenario PnLScenario) (*PnLSmileResult, error) {
	if legIndex < 0 || legIndex >= len(v.legs) || v.legs[legIndex].leg.Type != LegTypeOption {
		return nil, fmt.Errorf("Expected an option leg index")
	}
	leg := v.legs[legIndex].leg
	rawEval := float64(v.market.asOfTimestamp)
	if scenario.EvaluationTimestamp != nil {
		rawEval = float64(*scenario.EvaluationTimestamp)
	}
	evalTime, err := finite(rawEval, "evaluation time", float64(v.market.asOfTimestamp))
	if err != nil {
		return nil, err
	}
	if v.earliest != nil && evalTime > float64(*v.earliest) {
		return nil, fmt.Errorf("Evaluation after earliest expiration")
	}
	if _, err := finite(scenario.VolatilityShift, "IV shift", -math.Inf(1)); err != nil {
		return nil, err
	}
	if scenario.VolatilityModel != nil {
		if err := validateModel(*scenario.VolatilityModel); err != nil {
			return nil, err
		}
	}
	t := (float64(leg.ExpirationTimestamp) - evalTime) / floe.MillisecondsPerYear
	if t == 0 {
		return nil, fmt.Errorf("Expired options have no scenario IV")
	}
	rawSpot := v.market.spot
	if scenario.Spot != nil {
		rawSpot = *scenario.Spot
	}
	spot, err := finite(rawSpot, "spot", 0)
	if err != nil {
		return nil, err
	}

	ivs := make([]float64, len(strikes))
	for i, strike := range strikes {
		target := copyLeg(leg)
		target.Strike = strike
		rv, err := prepareVolatility(target, v.market, v.book)(scenario, evalTime, t)
		if err != nil {
			return nil, err
		}
		if rv.constant != nil {
			ivs[i] = *rv.constant
		} else {
			ivVal, err := rv.bySpot(spot)
			if err != nil {
				return nil, err
			}
			ivs[i] = ivVal
		}
	}

	return &PnLSmileResult{
		Strikes:             strikes,
		ImpliedVolatilities: ivs,
	}, nil
}

func (v *valuation) referenceVolatility() *float64 {
	var maxIV *float64
	for _, pl := range v.legs {
		if pl.leg.Type != LegTypeOption {
			continue
		}
		iv := baselineIV(pl.leg, v.market, v.book)
		if iv != nil && isFinite(*iv) && (maxIV == nil || *iv > *maxIV) {
			val := *iv
			maxIV = &val
		}
	}
	return maxIV
}
