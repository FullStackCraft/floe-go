package metrics

import (
	"math"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
	"github.com/FullStackCraft/floe-go/pnl"
)

// PositionMetricsOptions configures CalculatePositionMetrics.
type PositionMetricsOptions struct {
	pnl.PnLScenario
	Volatility *float64 `json:"volatility,omitempty"`
	Drift      *float64 `json:"drift,omitempty"`
}

// PositionMetrics holds probability of profit, expected value, conditional win/loss,
// Kelly fraction, reward-to-risk, break-evens, profit regions, and Greeks at the earliest expiration.
type PositionMetrics struct {
	TotalEntryCost      float64                `json:"totalEntryCost"`
	HorizonTimestamp    *int64                 `json:"horizonTimestamp"`
	DaysToExpiration    *float64               `json:"daysToExpiration"`
	Method              pnl.PnLBreakEvenMethod `json:"method"`
	MaxProfit           pnl.PnLBound           `json:"maxProfit"`
	MaxLoss             pnl.PnLBound           `json:"maxLoss"`
	BreakEvens          []float64              `json:"breakEvens"`
	ProfitRegions       []pnl.PnLRegion        `json:"profitRegions"`
	Volatility          *float64               `json:"volatility"`
	Drift               float64                `json:"drift"`
	ProbabilityOfProfit *float64               `json:"probabilityOfProfit"`
	ExpectedValue       *float64               `json:"expectedValue"`
	AverageProfit       *float64               `json:"averageProfit"`
	AverageLoss         *float64               `json:"averageLoss"`
	RewardToRiskRatio   *float64               `json:"rewardToRiskRatio"`
	KellyFraction       *float64               `json:"kellyFraction"`
	Greeks              pnl.PnLGreeks          `json:"greeks"`
}

type metricOutcomes struct {
	pop     *float64
	ev      *float64
	avgWin  *float64
	avgLoss *float64
	rr      *float64
	kelly   *float64
}

func boundRatio(profit, loss pnl.PnLBound) *float64 {
	if profit.Kind == pnl.BoundFinite && loss.Kind == pnl.BoundFinite && loss.Amount > 0 {
		v := profit.Amount / loss.Amount
		return &v
	}
	return nil
}

func addRegion(regions *[]pnl.PnLRegion, minVal float64, maxVal *float64) {
	n := len(*regions)
	if n > 0 && (*regions)[n-1].Max != nil && *(*regions)[n-1].Max == minVal {
		(*regions)[n-1].Max = maxVal
		return
	}
	*regions = append(*regions, pnl.PnLRegion{Min: minVal, Max: maxVal})
}

func buildOutcomes(win, lose, gain, loss float64, top, bottom pnl.PnLBound) metricOutcomes {
	win = math.Min(1, math.Max(0, win))
	lose = math.Min(1, math.Max(0, lose))
	ev := gain + loss
	var avgProfit *float64
	if win > 0 {
		v := gain / win
		avgProfit = &v
	}
	var avgLoss *float64
	if lose > 0 {
		v := -loss / lose
		avgLoss = &v
	}
	var kelly *float64
	if avgProfit != nil && avgLoss != nil && *avgProfit > 0 && *avgLoss > 0 {
		if kf, err := KellyFraction(win/(win+lose), (*avgProfit)/(*avgLoss)); err == nil {
			kelly = &kf
		}
	}
	return metricOutcomes{
		pop:     &win,
		ev:      &ev,
		avgWin:  avgProfit,
		avgLoss: avgLoss,
		rr:      boundRatio(top, bottom),
		kelly:   kelly,
	}
}

func certainOutcome(pnlVal float64, top, bottom pnl.PnLBound) metricOutcomes {
	win, lose := 0.0, 0.0
	if pnlVal > 0 {
		win = 1
	} else if pnlVal < 0 {
		lose = 1
	}
	return buildOutcomes(win, lose, math.Max(pnlVal, 0), math.Min(pnlVal, 0), top, bottom)
}

func analyticMetrics(legs []pnl.PnLLeg, fees float64, d lognormalDist) (
	pnl.PnLBreakEvenMethod,
	pnl.PnLBound,
	pnl.PnLBound,
	[]float64,
	[]pnl.PnLRegion,
	metricOutcomes,
) {
	roots, stats, pieces := pnl.ExpirationPayoffSummary(legs, fees)
	profitRegions := []pnl.PnLRegion{}
	for _, piece := range pieces {
		if piece.Sign > 0 {
			addRegion(&profitRegions, piece.Min, piece.Max)
		}
	}

	var out metricOutcomes
	if d.deviation == 0 || d.mean == 0 {
		x := d.mean
		chosen := pieces[len(pieces)-1]
		for _, p := range pieces {
			if x >= p.Min && (p.Max == nil || x <= *p.Max) {
				chosen = p
				break
			}
		}
		out = certainOutcome(chosen.Intercept+chosen.Slope*x, stats.MaxProfit, stats.MaxLoss)
	} else {
		win, lose, gain, loss := 0.0, 0.0, 0.0, 0.0
		for _, piece := range pieces {
			if piece.Sign == 0 {
				continue
			}
			upper := math.Inf(1)
			if piece.Max != nil {
				upper = *piece.Max
			}
			p := distMass(d, piece.Min, upper)
			e := piece.Intercept*p + piece.Slope*partialMean(d, piece.Min, upper)
			if piece.Sign > 0 {
				win += p
				gain += e
			} else {
				lose += p
				loss += e
			}
		}
		out = buildOutcomes(win, lose, gain, loss, stats.MaxProfit, stats.MaxLoss)
	}

	beCopy := make([]float64, len(roots.Prices))
	copy(beCopy, roots.Prices)
	return pnl.MethodAnalytic, stats.MaxProfit, stats.MaxLoss, beCopy, profitRegions, out
}

const (
	quadRange = 8.0
	quadSteps = 400
)

func stdNormalDensity(z float64) float64 {
	return math.Exp((-z*z)/2) / math.Sqrt(2*math.Pi)
}

func numericalMetrics(
	prep *pnl.PreparedPnLPosition,
	legs []pnl.PnLLeg,
	strikes []float64,
	scenario pnl.PnLScenario,
	horizon int64,
	d lognormalDist,
) (
	pnl.PnLBreakEvenMethod,
	pnl.PnLBound,
	pnl.PnLBound,
	[]float64,
	[]pnl.PnLRegion,
	metricOutcomes,
	error,
) {
	frontScen := scenario
	frontScen.EvaluationTimestamp = pnl.Int64(horizon)
	pointEval, _, err := prep.CompilePointEvaluator(frontScen)
	if err != nil {
		return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
	}

	cache := make(map[float64]float64, 1024)
	flags := pnl.PnLOutputOptions{IncludeLegBreakdown: true}
	valueFn := func(spot float64) (float64, error) {
		if cached, ok := cache[spot]; ok {
			return cached, nil
		}
		pt, err := pointEval(spot, flags)
		if err != nil {
			return 0, err
		}
		val := pt.PnL
		for _, legRes := range pt.Legs {
			src := legs[legRes.LegIndex]
			if src.Type != pnl.LegTypeOption || legRes.TimeToExpiry == nil || *legRes.TimeToExpiry == 0 {
				continue
			}
			floor := blackscholes.IntrinsicValue(spot, src.Strike, src.OptionType)
			if floor > legRes.TheoreticalPrice {
				mult := 100.0
				if src.Multiplier != nil {
					mult = *src.Multiplier
				}
				val += src.Quantity * mult * (floor - legRes.TheoreticalPrice)
			}
		}
		cache[spot] = val
		return val, nil
	}

	slope, scale := 0.0, 0.0
	for _, leg := range legs {
		units := leg.Quantity
		if leg.Type == pnl.LegTypeOption {
			mult := 100.0
			if leg.Multiplier != nil {
				mult = *leg.Multiplier
			}
			units = leg.Quantity * mult
		}
		scale += math.Abs(units)
		if leg.Type == pnl.LegTypeStock || leg.OptionType == floe.Call {
			slope += units
		}
	}
	if math.Abs(slope) <= 1e-12*scale {
		slope = 0
	}

	low := strikes[0]
	high := strikes[len(strikes)-1]
	var zs []float64
	if d.deviation > 0 {
		zs = make([]float64, quadSteps+1)
		for i := 0; i <= quadSteps; i++ {
			zs[i] = -quadRange + (2*quadRange*float64(i))/float64(quadSteps)
		}
	}
	far := 20 * math.Max(high, d.mean)
	if len(zs) > 0 {
		far = math.Max(far, 2*priceAt(d, quadRange))
	}

	candidates := make([]float64, 0, 4+len(strikes)+201+len(zs))
	candidates = append(candidates, 0, far, d.mean)
	candidates = append(candidates, strikes...)
	for i := 0; i <= 200; i++ {
		candidates = append(candidates, (low/4)*math.Pow((16*high)/low, float64(i)/200.0))
	}
	for _, z := range zs {
		candidates = append(candidates, priceAt(d, z))
	}
	allSorted := sortedUnique(candidates)
	prices := make([]float64, 0, len(allSorted))
	for _, x := range allSorted {
		if x <= far {
			prices = append(prices, x)
		}
	}

	top := math.Inf(-1)
	bottom := math.Inf(1)
	for _, x := range prices {
		y, err := valueFn(x)
		if err != nil {
			return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
		}
		if y > top {
			top = y
		}
		if y < bottom {
			bottom = y
		}
	}

	maxProfit := pnl.PnLBound{Kind: pnl.BoundFinite, Amount: math.Max(0, top)}
	if slope > 0 {
		maxProfit = pnl.PnLBound{Kind: pnl.BoundUnlimited}
	}
	maxLoss := pnl.PnLBound{Kind: pnl.BoundFinite, Amount: math.Max(0, -bottom)}
	if slope < 0 {
		maxLoss = pnl.PnLBound{Kind: pnl.BoundUnlimited}
	}

	roots, err := pnl.NumericalRoots(valueFn, 0, far, prices, nil)
	if err != nil {
		return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
	}

	edges := make([]float64, 0, len(roots.Prices)+2)
	edges = append(edges, 0)
	edges = append(edges, roots.Prices...)
	edges = append(edges, math.Inf(1))

	profitRegions := []pnl.PnLRegion{}
	win, lose := 0.0, 0.0
	for i := 0; i+1 < len(edges); i++ {
		a, b := edges[i], edges[i+1]
		probe := (a + b) / 2
		if math.IsInf(b, 1) {
			probe = math.Max(far, 2*a)
		}
		y, err := valueFn(probe)
		if err != nil {
			return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
		}
		sgn := 0
		if y > 0 {
			sgn = 1
		} else if y < 0 {
			sgn = -1
		} else if math.IsInf(b, 1) {
			if slope > 0 {
				sgn = 1
			} else if slope < 0 {
				sgn = -1
			}
		}
		if sgn > 0 {
			win += distMass(d, a, b)
			var maxPtr *float64
			if !math.IsInf(b, 1) {
				bv := b
				maxPtr = &bv
			}
			addRegion(&profitRegions, a, maxPtr)
		} else if sgn < 0 {
			lose += distMass(d, a, b)
		}
	}

	var out metricOutcomes
	if d.deviation == 0 || d.mean == 0 {
		yMean, err := valueFn(d.mean)
		if err != nil {
			return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
		}
		out = certainOutcome(yMean, maxProfit, maxLoss)
	} else {
		rawNodes := make([]float64, 0, len(zs)+len(roots.Prices)+len(strikes))
		rawNodes = append(rawNodes, zs...)
		for _, x := range roots.Prices {
			if x > 0 {
				rawNodes = append(rawNodes, quantileOf(d, x))
			}
		}
		for _, x := range strikes {
			if x > 0 {
				rawNodes = append(rawNodes, quantileOf(d, x))
			}
		}
		sortedNodes := sortedUnique(rawNodes)
		nodes := make([]float64, 0, len(sortedNodes))
		for _, z := range sortedNodes {
			if z >= -quadRange && z <= quadRange {
				nodes = append(nodes, z)
			}
		}

		weighted := func(z float64) (float64, float64, error) {
			y, err := valueFn(priceAt(d, z))
			if err != nil {
				return 0, 0, err
			}
			w := stdNormalDensity(z)
			return math.Max(y, 0) * w, math.Min(y, 0) * w, nil
		}

		gain, loss := 0.0, 0.0
		lg, ll, err := weighted(nodes[0])
		if err != nil {
			return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
		}
		for i := 1; i < len(nodes); i++ {
			mg, ml, err := weighted((nodes[i-1] + nodes[i]) / 2)
			if err != nil {
				return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
			}
			rg, rl, err := weighted(nodes[i])
			if err != nil {
				return "", pnl.PnLBound{}, pnl.PnLBound{}, nil, nil, metricOutcomes{}, err
			}
			h := (nodes[i] - nodes[i-1]) / 6.0
			gain += h * (lg + 4*mg + rg)
			loss += h * (ll + 4*ml + rl)
			lg, ll = rg, rl
		}
		out = buildOutcomes(win, lose, gain, loss, maxProfit, maxLoss)
	}

	return pnl.MethodNumerical, maxProfit, maxLoss, roots.Prices, profitRegions, out, nil
}

func horizonVolatility(legs []pnl.PnLLeg, pt *pnl.PnLPointResult, horizon int64) float64 {
	sum := 0.0
	count := 0
	for _, legRes := range pt.Legs {
		src := legs[legRes.LegIndex]
		if src.Type == pnl.LegTypeOption && src.ExpirationTimestamp == horizon && legRes.ImpliedVolatility != nil {
			sum += *legRes.ImpliedVolatility
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

// CalculatePositionMetrics computes POP, EV, conditional average win/loss, Kelly fraction,
// reward-to-risk, break-evens, profit regions, and Greeks at the strategy's earliest expiration.
func CalculatePositionMetrics(
	position pnl.PnLPosition,
	market pnl.PnLMarketContext,
	options *PositionMetricsOptions,
) (*PositionMetrics, error) {
	prep, err := pnl.PreparePnLPosition(position, market)
	if err != nil {
		return nil, err
	}
	var opts PositionMetricsOptions
	if options != nil {
		opts = *options
	}

	refSpot, _, r, q := prep.MarketParameters()
	rawSpot := refSpot
	if opts.Spot != nil {
		rawSpot = *opts.Spot
	}
	spot, err := finite(rawSpot, "spot", 0)
	if err != nil {
		return nil, err
	}

	pt, err := prep.CalculatePoint(&pnl.PnLPointOptions{
		PnLScenario:      opts.PnLScenario,
		PnLOutputOptions: pnl.PnLOutputOptions{IncludeGreeks: true, IncludeLegBreakdown: true},
	})
	if err != nil {
		return nil, err
	}
	now := pt.Scenario.EvaluationTimestamp

	drift := r - q
	if opts.Drift != nil {
		drift, err = finite(*opts.Drift, "drift", -math.Inf(1))
		if err != nil {
			return nil, err
		}
	}

	legs := prep.Legs()
	fees := prep.Fees()
	horizon := prep.EarliestExpiration

	if horizon == nil {
		roots, stats, pieces := pnl.ExpirationPayoffSummary(legs, fees)
		profitRegions := []pnl.PnLRegion{}
		for _, p := range pieces {
			if p.Sign > 0 {
				addRegion(&profitRegions, p.Min, p.Max)
			}
		}
		beCopy := make([]float64, len(roots.Prices))
		copy(beCopy, roots.Prices)
		return &PositionMetrics{
			TotalEntryCost:    prep.TotalEntryCost,
			HorizonTimestamp:  nil,
			DaysToExpiration:  nil,
			Method:            pnl.MethodAnalytic,
			MaxProfit:         stats.MaxProfit,
			MaxLoss:           stats.MaxLoss,
			BreakEvens:        beCopy,
			ProfitRegions:     profitRegions,
			Volatility:        nil,
			Drift:             drift,
			RewardToRiskRatio: boundRatio(stats.MaxProfit, stats.MaxLoss),
			Greeks:            *pt.Greeks,
		}, nil
	}

	vol := horizonVolatility(legs, pt, *horizon)
	if opts.Volatility != nil {
		vol, err = finite(*opts.Volatility, "volatility", 0)
		if err != nil {
			return nil, err
		}
	}

	d, err := buildLognormal(LognormalPriceParams{
		Spot:          spot,
		Volatility:    vol,
		TimeToExpiry:  float64(*horizon-now) / floe.MillisecondsPerYear,
		RiskFreeRate:  r,
		DividendYield: q,
		Drift:         &drift,
	})
	if err != nil {
		return nil, err
	}

	var (
		method        pnl.PnLBreakEvenMethod
		maxProfit     pnl.PnLBound
		maxLoss       pnl.PnLBound
		breakEvens    []float64
		profitRegions []pnl.PnLRegion
		out           metricOutcomes
	)
	if prep.Horizon() == pnl.HorizonExpiration {
		method, maxProfit, maxLoss, breakEvens, profitRegions, out = analyticMetrics(legs, fees, d)
	} else {
		method, maxProfit, maxLoss, breakEvens, profitRegions, out, err = numericalMetrics(
			prep,
			legs,
			prep.Strikes(),
			opts.PnLScenario,
			*horizon,
			d,
		)
		if err != nil {
			return nil, err
		}
	}

	horizonCopy := *horizon
	dte := float64(*horizon-now) / floe.MillisecondsPerDay
	volCopy := vol

	return &PositionMetrics{
		TotalEntryCost:      prep.TotalEntryCost,
		HorizonTimestamp:    &horizonCopy,
		DaysToExpiration:    &dte,
		Method:              method,
		MaxProfit:           maxProfit,
		MaxLoss:             maxLoss,
		BreakEvens:          breakEvens,
		ProfitRegions:       profitRegions,
		Volatility:          &volCopy,
		Drift:               drift,
		ProbabilityOfProfit: out.pop,
		ExpectedValue:       out.ev,
		AverageProfit:       out.avgWin,
		AverageLoss:         out.avgLoss,
		RewardToRiskRatio:   out.rr,
		KellyFraction:       out.kelly,
		Greeks:              *pt.Greeks,
	}, nil
}
