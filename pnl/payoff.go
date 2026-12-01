package pnl

import (
	"math"
	"sort"
	"sync"

	floe "github.com/FullStackCraft/floe-go"
)

const floatEpsilon = 2.220446049250313e-16
const relativeTolerance = 1024 * floatEpsilon

func appendRegion(regions *[]PnLRegion, min float64, max *float64) {
	n := len(*regions)
	if n > 0 && (*regions)[n-1].Max != nil && *(*regions)[n-1].Max == min {
		(*regions)[n-1].Max = max
		return
	}
	*regions = append(*regions, PnLRegion{Min: min, Max: max})
}

type exactPayoff struct {
	rootsOnce  sync.Once
	statsOnce  sync.Once
	rootsVal   PnLBreakEvens
	statsVal   PnLExpirationStatistics
	buildRoots func() PnLBreakEvens
	buildStats func() PnLExpirationStatistics
}

func (e *exactPayoff) roots() PnLBreakEvens {
	e.rootsOnce.Do(func() {
		e.rootsVal = e.buildRoots()
	})
	return e.rootsVal
}

func (e *exactPayoff) statistics() PnLExpirationStatistics {
	e.statsOnce.Do(func() {
		e.statsVal = e.buildStats()
	})
	return e.statsVal
}

// expirationPayoff computes the exact piecewise-linear expiration payoff of a same-expiration position.
func expirationPayoff(legs []PnLLeg, fees float64) *exactPayoff {
	constant := math.Abs(fees)
	linear := 0.0
	finalSlope := 0.0
	strikeSet := make(map[float64]struct{})

	for _, leg := range legs {
		if leg.Type == LegTypeStock {
			finalSlope += leg.Quantity
			linear += math.Abs(leg.Quantity)
			constant += math.Abs(leg.Quantity * leg.EntryPrice)
		} else {
			mult := 100.0
			if leg.Multiplier != nil {
				mult = *leg.Multiplier
			}
			units := leg.Quantity * mult
			if leg.OptionType == floe.Call {
				finalSlope += units
			}
			linear += math.Abs(units)
			constant += math.Abs(units) * (leg.Strike + leg.EntryPrice)
			strikeSet[leg.Strike] = struct{}{}
		}
	}

	strikes := make([]float64, 0, len(strikeSet))
	for s := range strikeSet {
		strikes = append(strikes, s)
	}
	sort.Float64s(strikes)

	xs := make([]float64, 0, 1+len(strikes))
	xs = append(xs, 0)
	for _, s := range strikes {
		if s != 0 {
			xs = append(xs, s)
		}
	}

	tolerance := func(x float64) float64 {
		return relativeTolerance * (constant + linear*x)
	}

	ys := make([]float64, len(xs))
	for i, x := range xs {
		y := -fees
		for _, leg := range legs {
			if leg.Type == LegTypeStock {
				y += leg.Quantity * (x - leg.EntryPrice)
			} else {
				mult := 100.0
				if leg.Multiplier != nil {
					mult = *leg.Multiplier
				}
				var payoff float64
				if leg.OptionType == floe.Call {
					payoff = math.Max(0, x-leg.Strike)
				} else {
					payoff = math.Max(0, leg.Strike-x)
				}
				y += leg.Quantity * mult * (payoff - leg.EntryPrice)
			}
		}
		if math.Abs(y) <= tolerance(x) {
			ys[i] = 0
		} else {
			ys[i] = y
		}
	}

	if math.Abs(finalSlope) <= relativeTolerance*linear {
		finalSlope = 0
	}
	last := len(xs) - 1

	buildRoots := func() PnLBreakEvens {
		prices := []float64{}
		ranges := []PnLRegion{}
		for i := 0; i <= last; i++ {
			x := xs[i]
			y := ys[i]
			if i < last {
				next := ys[i+1]
				if y == 0 && next == 0 {
					appendRegion(&ranges, x, Float64(xs[i+1]))
				} else if y == 0 {
					prices = append(prices, x)
				} else if next != 0 && (y < 0) != (next < 0) {
					prices = append(prices, x+((xs[i+1]-x)*y)/(y-next))
				}
			} else if y == 0 && finalSlope == 0 {
				appendRegion(&ranges, x, nil)
			} else if y == 0 {
				prices = append(prices, x)
			} else if finalSlope != 0 && (y < 0) != (finalSlope < 0) {
				prices = append(prices, x-y/finalSlope)
			}
		}

		filtered := make([]float64, 0, len(prices))
		for _, x := range prices {
			inside := false
			for _, r := range ranges {
				if x >= r.Min && (r.Max == nil || x <= *r.Max) {
					inside = true
					break
				}
			}
			if !inside {
				filtered = append(filtered, x)
			}
		}

		return PnLBreakEvens{
			Prices:    filtered,
			Ranges:    ranges,
			Method:    MethodAnalytic,
			Complete:  true,
			Converged: true,
			Domain:    PnLRegion{Min: 0, Max: nil},
		}
	}

	extremum := func(sign float64) (PnLBound, []PnLRegion) {
		if sign*finalSlope > 0 {
			return PnLBound{Kind: BoundUnlimited}, []PnLRegion{}
		}
		extreme := math.Inf(-1)
		for _, y := range ys {
			if sign*y > extreme {
				extreme = sign * y
			}
		}
		regions := []PnLRegion{}
		if extreme >= 0 {
			at := func(i int) bool {
				return math.Abs(sign*ys[i]-extreme) <= tolerance(xs[i])
			}
			for i := 0; i <= last; i++ {
				if !at(i) {
					continue
				}
				var flat bool
				if i < last {
					flat = at(i + 1)
				} else {
					flat = finalSlope == 0
				}
				if flat {
					if i < last {
						appendRegion(&regions, xs[i], Float64(xs[i+1]))
					} else {
						appendRegion(&regions, xs[i], nil)
					}
				} else {
					appendRegion(&regions, xs[i], Float64(xs[i]))
				}
			}
		}
		return PnLBound{Kind: BoundFinite, Amount: math.Max(0, extreme)}, regions
	}

	buildStats := func() PnLExpirationStatistics {
		profitBound, profitRegions := extremum(1)
		lossBound, lossRegions := extremum(-1)
		return PnLExpirationStatistics{
			MaxProfit:        profitBound,
			MaxLoss:          lossBound,
			MaxProfitRegions: profitRegions,
			MaxLossRegions:   lossRegions,
		}
	}

	return &exactPayoff{
		buildRoots: buildRoots,
		buildStats: buildStats,
	}
}
