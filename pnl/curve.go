package pnl

import (
	"fmt"
	"math"

	floe "github.com/FullStackCraft/floe-go"
)

func defaultRange(v *valuation) PnLPriceRange {
	lower := v.market.spot
	if len(v.strikes) > 0 && v.strikes[0] < lower {
		lower = v.strikes[0]
	}
	upper := math.Max(v.market.spot, 1)
	if len(v.strikes) > 0 && v.strikes[len(v.strikes)-1] > upper {
		upper = v.strikes[len(v.strikes)-1]
	}
	sigma := v.referenceVolatility()
	if sigma == nil {
		return PnLPriceRange{Min: lower * 0.8, Max: upper * 1.2, Points: 500}
	}
	years := 0.0
	if v.earliest != nil {
		years = float64(*v.earliest-v.market.asOfTimestamp) / floe.MillisecondsPerYear
	}
	width := math.Min(0.75, math.Max(0.05, 2*(*sigma)*math.Sqrt(years)))
	return PnLPriceRange{
		Min:    lower * math.Exp(-width),
		Max:    upper * math.Exp(width),
		Points: 500,
	}
}

func curveGrid(v *valuation, options PnLCurveOptions) ([]float64, error) {
	if len(options.Spots) > 0 && options.PriceRange != nil {
		return nil, fmt.Errorf("Choose spots or a price range")
	}
	if len(options.Spots) > 0 {
		return coordinates(options.Spots, "spots", 0)
	}
	r := defaultRange(v)
	if options.PriceRange != nil {
		r = *options.PriceRange
	}
	return buildGrid(r)
}

func cloneRegion(r PnLRegion) PnLRegion {
	if r.Max == nil {
		return PnLRegion{Min: r.Min, Max: nil}
	}
	m := *r.Max
	return PnLRegion{Min: r.Min, Max: &m}
}

func cloneRegions(rs []PnLRegion) []PnLRegion {
	out := make([]PnLRegion, len(rs))
	for i, r := range rs {
		out[i] = cloneRegion(r)
	}
	return out
}

type compactBuffer struct {
	values []float64
	offset int
}

type curveWriteResult struct {
	meta             PnLCurveMetadata
	points           []PnLPoint
	significantSpots []float64
}

func writeCurve(
	v *valuation,
	options PnLCurveOptions,
	base []float64,
	compact *compactBuffer,
) (curveWriteResult, error) {
	slice, err := v.compile(options.PnLScenario, nil)
	if err != nil {
		return curveWriteResult{}, err
	}

	linear := v.horizon == HorizonStock ||
		(v.horizon == HorizonExpiration && v.earliest != nil && slice.metadata.EvaluationTimestamp == *v.earliest)
	minVal := base[0]
	maxVal := base[len(base)-1]

	anchors := make([]float64, 0, 1+len(v.strikes)+8)
	anchors = append(anchors, v.market.spot)
	anchors = append(anchors, v.strikes...)

	pnlCurrent, err := slice.pnl(v.market.spot)
	if err != nil {
		return curveWriteResult{}, err
	}

	meta := PnLCurveMetadata{
		Scenario:         slice.metadata,
		CurrentSpot:      v.market.spot,
		TotalEntryCost:   v.totalEntryCost,
		PnLAtCurrentSpot: pnlCurrent,
		PriceRange:       PnLPriceRange{Min: minVal, Max: maxVal, Points: len(base)},
	}

	includeStats := options.IncludeStatistics == nil || *options.IncludeStatistics
	includeBE := options.IncludeBreakEvens == nil || *options.IncludeBreakEvens

	var exact *exactPayoff
	if v.horizon != HorizonFrontExpiration && (includeStats || (linear && includeBE)) {
		exact = v.exactPayoff()
	}

	if includeStats {
		if exact != nil {
			s := exact.statistics()
			meta.ExpirationStatistics = &PnLExpirationStatistics{
				MaxProfit:        s.MaxProfit,
				MaxLoss:          s.MaxLoss,
				MaxProfitRegions: cloneRegions(s.MaxProfitRegions),
				MaxLossRegions:   cloneRegions(s.MaxLossRegions),
			}
		} else {
			meta.ExpirationStatistics = &PnLExpirationStatistics{
				MaxProfit:        PnLBound{Kind: BoundUnavailable},
				MaxLoss:          PnLBound{Kind: BoundUnavailable},
				MaxProfitRegions: []PnLRegion{},
				MaxLossRegions:   []PnLRegion{},
			}
		}
	}

	if includeBE {
		var roots PnLBreakEvens
		if linear {
			roots = exact.roots()
		} else {
			searchMax := maxVal
			if searchMax == minVal {
				searchMax = maxVal + math.Max(1, maxVal*0.2)
			}
			roots, err = numericalRoots(slice.pnl, minVal, searchMax, anchors, options.RootSearch)
			if err != nil {
				return curveWriteResult{}, err
			}
		}
		pricesCopy := make([]float64, len(roots.Prices))
		copy(pricesCopy, roots.Prices)
		meta.BreakEvens = &PnLBreakEvens{
			Prices:    pricesCopy,
			Ranges:    cloneRegions(roots.Ranges),
			Domain:    cloneRegion(roots.Domain),
			Method:    roots.Method,
			Complete:  roots.Complete,
			Converged: roots.Converged,
		}
		anchors = append(anchors, roots.Prices...)
		for _, r := range roots.Ranges {
			anchors = append(anchors, r.Min)
			if r.Max != nil {
				anchors = append(anchors, *r.Max)
			}
		}
	}

	inDomain := make([]float64, 0, len(anchors))
	for _, x := range anchors {
		if x >= minVal && x <= maxVal {
			inDomain = append(inDomain, x)
		}
	}
	significantSpots := sortedUnique(inDomain)

	spots := base
	if compact == nil {
		combined := make([]float64, 0, len(base)+len(significantSpots))
		combined = append(combined, base...)
		combined = append(combined, significantSpots...)
		spots = sortedUnique(combined)
	}
	meta.PriceRange.Points = len(spots)

	expirySlice := slice
	if options.IncludeExpirationCurve && v.earliest != nil && *v.earliest != slice.metadata.EvaluationTimestamp {
		expScenario := options.PnLScenario
		expTs := *v.earliest
		expScenario.EvaluationTimestamp = &expTs
		expirySlice, err = v.compile(expScenario, nil)
		if err != nil {
			return curveWriteResult{}, err
		}
	}

	details := compact == nil || options.IncludeGreeks || options.IncludeLegBreakdown || options.IncludeExpirationCurve
	var points []PnLPoint
	if details {
		points = make([]PnLPoint, 0, len(spots))
	}

	var stats *PnLSampledStatistics
	for i, spot := range spots {
		var pnlVal float64
		if details {
			pt, err := slice.point(spot, options.PnLOutputOptions)
			if err != nil {
				return curveWriteResult{}, err
			}
			pnlVal = pt.PnL
			if options.IncludeExpirationCurve {
				expPnL := pnlVal
				if expirySlice != slice {
					expPnL, err = expirySlice.pnl(spot)
					if err != nil {
						return curveWriteResult{}, err
					}
				}
				pt.ExpirationPnL = &expPnL
			}
			points = append(points, pt)
		} else {
			pnlVal, err = slice.pnl(spot)
			if err != nil {
				return curveWriteResult{}, err
			}
		}

		if compact != nil {
			compact.values[compact.offset+i] = pnlVal
		}
		if includeStats {
			if stats == nil {
				stats = &PnLSampledStatistics{
					MinPnL:     pnlVal,
					MaxPnL:     pnlVal,
					MinPnLSpot: spot,
					MaxPnLSpot: spot,
				}
			} else {
				if pnlVal < stats.MinPnL {
					stats.MinPnL = pnlVal
					stats.MinPnLSpot = spot
				}
				if pnlVal > stats.MaxPnL {
					stats.MaxPnL = pnlVal
					stats.MaxPnLSpot = spot
				}
			}
		}
	}
	if stats != nil {
		meta.SampledStatistics = stats
	}

	return curveWriteResult{
		meta:             meta,
		points:           points,
		significantSpots: significantSpots,
	}, nil
}
