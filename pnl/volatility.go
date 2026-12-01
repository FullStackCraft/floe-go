package pnl

import (
	"fmt"
	"math"
	"sort"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/hedgeflow"
)

type smile struct {
	years   float64
	strikes []float64
	ivs     []float64
}

type smileBook struct {
	calls []smile
	puts  []smile
}

func (b smileBook) forOptionType(optType floe.OptionType) []smile {
	if optType == floe.Call {
		return b.calls
	}
	return b.puts
}

// indexSmiles snapshots legacy percentage IV surfaces once per option side.
func indexSmiles(surfaces []floe.IVSurface, asOf int64) (smileBook, error) {
	var book smileBook
	asOfFloat := float64(asOf)

	for _, s := range surfaces {
		expFloat, err := finite(float64(s.ExpirationDate), "surface expiration", -math.Inf(1))
		if err != nil {
			return smileBook{}, err
		}
		years := (expFloat - asOfFloat) / floe.MillisecondsPerYear
		if years <= 0 {
			continue
		}
		strikes, err := coordinates(s.Strikes, "surface strikes", minPositiveFloat)
		if err != nil {
			return smileBook{}, err
		}
		sourceIVs := s.SmoothedIVs
		if len(sourceIVs) == 0 {
			sourceIVs = s.RawIVs
		}
		if len(strikes) != len(sourceIVs) || (s.PutCall != floe.Call && s.PutCall != floe.Put) {
			return smileBook{}, fmt.Errorf("Invalid IV surface")
		}
		ivs := make([]float64, len(sourceIVs))
		for i, raw := range sourceIVs {
			v, err := finite(raw, "surface IV", 0)
			if err != nil {
				return smileBook{}, err
			}
			ivs[i] = v / 100.0
		}
		entry := smile{years: years, strikes: strikes, ivs: ivs}
		if s.PutCall == floe.Call {
			book.calls = append(book.calls, entry)
		} else {
			book.puts = append(book.puts, entry)
		}
	}

	sortAndCheck := func(smiles []smile) error {
		sort.Slice(smiles, func(i, j int) bool { return smiles[i].years < smiles[j].years })
		for i := 1; i < len(smiles); i++ {
			if smiles[i].years == smiles[i-1].years {
				return fmt.Errorf("Duplicate smile expiration")
			}
		}
		return nil
	}
	if err := sortAndCheck(book.calls); err != nil {
		return smileBook{}, err
	}
	if err := sortAndCheck(book.puts); err != nil {
		return smileBook{}, err
	}
	return book, nil
}

func smileAt(smiles []smile, years float64) func(strike float64) float64 {
	if len(smiles) == 0 {
		return nil
	}
	upperIdx := len(smiles) - 1
	for i, s := range smiles {
		if s.years >= years {
			upperIdx = i
			break
		}
	}
	lowerIdx := upperIdx - 1
	if lowerIdx < 0 {
		lowerIdx = 0
	}
	upper := smiles[upperIdx]
	lower := smiles[lowerIdx]
	at := func(s smile, k float64) float64 {
		return hedgeflow.InterpolateIVAtStrike(s.strikes, s.ivs, k)
	}
	if years >= upper.years || upperIdx == lowerIdx {
		return func(k float64) float64 { return at(upper, k) }
	}
	weight := (years - lower.years) / (upper.years - lower.years)
	return func(k float64) float64 {
		lo := at(lower, k)
		hi := at(upper, k)
		return math.Sqrt(((1-weight)*lower.years*lo*lo + weight*upper.years*hi*hi) / years)
	}
}

func validateModel(model PnLVolatilityModel) error {
	switch model.Kind {
	case ModelConstant, ModelStickyStrike, ModelStickyMoneyness:
		return nil
	case ModelDynamic, ModelCoupled:
		for _, v := range []float64{model.BetaReturn, model.BetaAbsReturn, model.Skew, model.Curvature, model.AnnualDrift} {
			if _, err := finite(v, "volatility coefficient", -math.Inf(1)); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("Unknown volatility model")
	}
}

func baselineIV(leg PnLLeg, market cleanMarket, book smileBook) *float64 {
	if leg.ImpliedVolatility != nil {
		v := *leg.ImpliedVolatility
		return &v
	}
	years := float64(leg.ExpirationTimestamp-market.asOfTimestamp) / floe.MillisecondsPerYear
	ref := smileAt(book.forOptionType(leg.OptionType), years)
	if ref == nil {
		return nil
	}
	v := ref(leg.Strike)
	return &v
}

type resolvedVol struct {
	constant *float64
	bySpot   func(spot float64) (float64, error)
}

func prepareVolatility(
	leg PnLLeg,
	market cleanMarket,
	book smileBook,
) func(scenario PnLScenario, evalTime float64, timeToExpiry float64) (resolvedVol, error) {
	years := float64(leg.ExpirationTimestamp-market.asOfTimestamp) / floe.MillisecondsPerYear
	smiles := book.forOptionType(leg.OptionType)
	reference := smileAt(smiles, years)
	var base *float64
	if leg.ImpliedVolatility != nil {
		v := *leg.ImpliedVolatility
		base = &v
	} else if reference != nil {
		v := reference(leg.Strike)
		base = &v
	}

	return func(scenario PnLScenario, evalTime float64, timeToExpiry float64) (resolvedVol, error) {
		model := PnLVolatilityModel{Kind: ModelConstant}
		if scenario.VolatilityModel != nil {
			model = *scenario.VolatilityModel
		}
		shift := scenario.VolatilityShift
		shifted := func(iv float64) (float64, error) {
			v, err := finite(iv+shift, "resolved IV", -math.Inf(1))
			if err != nil {
				return 0, err
			}
			return math.Max(0, v), nil
		}
		elapsedTime := (evalTime - float64(market.asOfTimestamp)) / floe.MillisecondsPerYear

		if scenario.VolatilityResolver != nil {
			evalTs := int64(math.Round(evalTime))
			legCopy := copyLeg(leg)
			var baseCopy *float64
			if base != nil {
				bv := *base
				baseCopy = &bv
			}
			return resolvedVol{
				bySpot: func(scenarioSpot float64) (float64, error) {
					raw := scenario.VolatilityResolver(PnLVolatilityContext{
						Leg:                 legCopy,
						BaseIV:              baseCopy,
						ReferenceSpot:       market.spot,
						ScenarioSpot:        scenarioSpot,
						ReferenceTimestamp:  market.asOfTimestamp,
						EvaluationTimestamp: evalTs,
						TimeToExpiry:        timeToExpiry,
						ElapsedTime:         elapsedTime,
					})
					return shifted(raw)
				},
			}, nil
		}

		if base == nil {
			label := leg.ID
			if label == "" {
				label = fmt.Sprintf("%v", leg.Strike)
			}
			return resolvedVol{}, fmt.Errorf("Missing IV for option leg %s", label)
		}
		baseline := *base

		if model.Kind == ModelConstant {
			v, err := shifted(baseline)
			if err != nil {
				return resolvedVol{}, err
			}
			return resolvedVol{constant: &v}, nil
		}

		if (model.Kind == ModelStickyStrike || model.Kind == ModelStickyMoneyness) && reference == nil {
			return resolvedVol{}, fmt.Errorf("Sticky volatility models require an IV surface for this option side")
		}
		if model.Kind == ModelStickyStrike {
			v, err := shifted(reference(leg.Strike))
			if err != nil {
				return resolvedVol{}, err
			}
			return resolvedVol{constant: &v}, nil
		}
		if market.spot <= 0 {
			return resolvedVol{}, fmt.Errorf("Relative volatility models require a positive reference spot")
		}

		equivalentStrike := func(spot float64) float64 {
			if spot == 0 {
				return math.Inf(1)
			}
			return leg.Strike * (market.spot / spot)
		}

		if model.Kind == ModelStickyMoneyness {
			return resolvedVol{
				bySpot: func(spot float64) (float64, error) {
					return shifted(reference(equivalentStrike(spot)))
				},
			}, nil
		}

		if model.Kind != ModelDynamic && model.Kind != ModelCoupled {
			return resolvedVol{}, fmt.Errorf("Unexpected volatility model")
		}

		var dynamicSmile func(strike float64) float64
		if model.Kind == ModelDynamic {
			dynamicSmile = smileAt(smiles, timeToExpiry)
		}
		return resolvedVol{
			bySpot: func(spot float64) (float64, error) {
				logReturn := math.Log(math.Max(spot/market.spot, 1e-8))
				m := math.Log(leg.Strike/market.spot) - logReturn
				iv := baseline
				if dynamicSmile != nil {
					iv = dynamicSmile(equivalentStrike(spot))
				}
				return shifted(
					iv +
						model.BetaReturn*logReturn +
						model.BetaAbsReturn*math.Abs(logReturn) +
						model.Skew*m +
						model.Curvature*m*m +
						model.AnnualDrift*elapsedTime,
				)
			},
		}, nil
	}
}
