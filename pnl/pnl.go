package pnl

import (
	"fmt"
	"math"
)

// PreparedPnLPosition snapshots a strategy and its market data for repeated valuations.
// Safe for concurrent use across goroutines.
type PreparedPnLPosition struct {
	EarliestExpiration *int64
	TotalEntryCost     float64
	valuation          *valuation
}

// Legs returns a defensive copy of the validated legs in the prepared position.
func (p *PreparedPnLPosition) Legs() []PnLLeg {
	if p == nil || p.valuation == nil {
		return nil
	}
	out := make([]PnLLeg, len(p.valuation.rawLegs))
	for i, l := range p.valuation.rawLegs {
		out[i] = copyLeg(l)
	}
	return out
}

// Fees returns the validated position-level fees.
func (p *PreparedPnLPosition) Fees() float64 {
	if p == nil || p.valuation == nil {
		return 0
	}
	return p.valuation.fees
}

// Strikes returns a sorted unique slice of option strikes in the position.
func (p *PreparedPnLPosition) Strikes() []float64 {
	if p == nil || p.valuation == nil {
		return nil
	}
	out := make([]float64, len(p.valuation.strikes))
	copy(out, p.valuation.strikes)
	return out
}

// Horizon returns the position's natural evaluation horizon.
func (p *PreparedPnLPosition) Horizon() PnLHorizon {
	if p == nil || p.valuation == nil {
		return HorizonStock
	}
	return p.valuation.horizon
}

// MarketParameters returns the validated reference market parameters.
func (p *PreparedPnLPosition) MarketParameters() (spot float64, asOf int64, riskFreeRate float64, dividendYield float64) {
	if p == nil || p.valuation == nil {
		return 0, 0, 0, 0
	}
	m := p.valuation.market
	return m.spot, m.asOfTimestamp, m.riskFreeRate, m.dividendYield
}

// CompilePointEvaluator compiles a scenario once for repeated point evaluations across spots.
func (p *PreparedPnLPosition) CompilePointEvaluator(scenario PnLScenario) (func(spot float64, flags PnLOutputOptions) (PnLPoint, error), PnLScenarioMetadata, error) {
	if p == nil || p.valuation == nil {
		return nil, PnLScenarioMetadata{}, fmt.Errorf("Expected a prepared FLOE position")
	}
	slice, err := p.valuation.compile(scenario, nil)
	if err != nil {
		return nil, PnLScenarioMetadata{}, err
	}
	return slice.point, slice.metadata, nil
}

// PreparePnLPosition snapshots a strategy and its market data for repeated valuations.
func PreparePnLPosition(position PnLPosition, market PnLMarketContext) (*PreparedPnLPosition, error) {
	v, err := prepareValuation(position, market)
	if err != nil {
		return nil, err
	}
	var earliestCopy *int64
	if v.earliest != nil {
		e := *v.earliest
		earliestCopy = &e
	}
	return &PreparedPnLPosition{
		EarliestExpiration: earliestCopy,
		TotalEntryCost:     v.totalEntryCost,
		valuation:          v,
	}, nil
}

// CalculatePoint evaluates one hypothetical spot and scenario state.
func (p *PreparedPnLPosition) CalculatePoint(options *PnLPointOptions) (*PnLPointResult, error) {
	if p == nil || p.valuation == nil {
		return nil, fmt.Errorf("Expected a prepared FLOE position")
	}
	var opts PnLPointOptions
	if options != nil {
		opts = *options
	}
	rawSpot := p.valuation.market.spot
	if opts.Spot != nil {
		rawSpot = *opts.Spot
	}
	spot, err := finite(rawSpot, "spot", 0)
	if err != nil {
		return nil, err
	}
	slice, err := p.valuation.compile(opts.PnLScenario, nil)
	if err != nil {
		return nil, err
	}
	pt, err := slice.point(spot, opts.PnLOutputOptions)
	if err != nil {
		return nil, err
	}
	if opts.IncludeExpirationCurve {
		expPnL := pt.PnL
		if p.valuation.earliest != nil && *p.valuation.earliest != slice.metadata.EvaluationTimestamp {
			expScenario := opts.PnLScenario
			expTs := *p.valuation.earliest
			expScenario.EvaluationTimestamp = &expTs
			expSlice, err := p.valuation.compile(expScenario, nil)
			if err != nil {
				return nil, err
			}
			expPnL, err = expSlice.pnl(spot)
			if err != nil {
				return nil, err
			}
		}
		pt.ExpirationPnL = &expPnL
	}
	return &PnLPointResult{
		PnLPoint: pt,
		Scenario: slice.metadata,
	}, nil
}

// CalculateCurve evaluates a spot slice and optionally calculates roots and statistics.
func (p *PreparedPnLPosition) CalculateCurve(options *PnLCurveOptions) (*PnLCurveResult, error) {
	if p == nil || p.valuation == nil {
		return nil, fmt.Errorf("Expected a prepared FLOE position")
	}
	var opts PnLCurveOptions
	if options != nil {
		opts = *options
	}
	base, err := curveGrid(p.valuation, opts)
	if err != nil {
		return nil, err
	}
	res, err := writeCurve(p.valuation, opts, base, nil)
	if err != nil {
		return nil, err
	}
	return &PnLCurveResult{
		PnLCurveMetadata: res.meta,
		Points:           res.points,
	}, nil
}

// CalculateSurface evaluates a rectangular slice across two distinct dimensions in row-major order.
func (p *PreparedPnLPosition) CalculateSurface(options PnLSurfaceOptions) (*PnLSurfaceResult, error) {
	if p == nil || p.valuation == nil {
		return nil, fmt.Errorf("Expected a prepared FLOE position")
	}
	return computeSurface(p.valuation, options)
}

// ResolveSmile resolves decimal implied volatilities across strikes for a given option leg.
func (p *PreparedPnLPosition) ResolveSmile(legIndex int, strikes []float64, scenario *PnLScenario) (*PnLSmileResult, error) {
	if p == nil || p.valuation == nil {
		return nil, fmt.Errorf("Expected a prepared FLOE position")
	}
	coords, err := coordinates(strikes, "smile strikes", minPositiveFloat)
	if err != nil {
		return nil, err
	}
	var scen PnLScenario
	if scenario != nil {
		scen = *scenario
	}
	return p.valuation.resolveSmile(legIndex, coords, scen)
}

// CalculateEnvelope computes pointwise min and max P&L across stress scenarios.
func (p *PreparedPnLPosition) CalculateEnvelope(options *PnLCurveOptions, scenarios []PnLScenario) (*PnLEnvelopeResult, error) {
	if p == nil || p.valuation == nil {
		return nil, fmt.Errorf("Expected a prepared FLOE position")
	}
	if len(scenarios) == 0 {
		return nil, fmt.Errorf("Envelope requires scenarios")
	}
	var opts PnLCurveOptions
	if options != nil {
		opts = *options
	}
	spots, err := curveGrid(p.valuation, opts)
	if err != nil {
		return nil, err
	}
	minPnL := make([]float64, len(spots))
	maxPnL := make([]float64, len(spots))
	for i := range spots {
		minPnL[i] = math.Inf(1)
		maxPnL[i] = math.Inf(-1)
	}
	for _, stress := range scenarios {
		merged := mergeScenario(opts.PnLScenario, stress)
		slice, err := p.valuation.compile(merged, nil)
		if err != nil {
			return nil, err
		}
		for i, s := range spots {
			val, err := slice.pnl(s)
			if err != nil {
				return nil, err
			}
			if val < minPnL[i] {
				minPnL[i] = val
			}
			if val > maxPnL[i] {
				maxPnL[i] = val
			}
		}
	}
	return &PnLEnvelopeResult{
		Spots:  spots,
		MinPnL: minPnL,
		MaxPnL: maxPnL,
	}, nil
}

// CalculatePnL evaluates one hypothetical state against the supplied entry prices.
func CalculatePnL(position PnLPosition, market PnLMarketContext, scenario *PnLPointOptions) (*PnLPointResult, error) {
	p, err := PreparePnLPosition(position, market)
	if err != nil {
		return nil, err
	}
	return p.CalculatePoint(scenario)
}

// CalculatePnLCurve evaluates a spot slice and optionally calculates roots and statistics.
func CalculatePnLCurve(position PnLPosition, market PnLMarketContext, options *PnLCurveOptions) (*PnLCurveResult, error) {
	p, err := PreparePnLPosition(position, market)
	if err != nil {
		return nil, err
	}
	return p.CalculateCurve(options)
}

// CalculatePnLSurface evaluates a rectangular slice across two distinct dimensions in row-major order.
func CalculatePnLSurface(position PnLPosition, market PnLMarketContext, options PnLSurfaceOptions) (*PnLSurfaceResult, error) {
	p, err := PreparePnLPosition(position, market)
	if err != nil {
		return nil, err
	}
	return p.CalculateSurface(options)
}

func mergeScenario(base, override PnLScenario) PnLScenario {
	out := base
	if override.Spot != nil {
		out.Spot = override.Spot
	}
	if override.EvaluationTimestamp != nil {
		out.EvaluationTimestamp = override.EvaluationTimestamp
	}
	if override.VolatilityShift != 0 {
		out.VolatilityShift = override.VolatilityShift
	}
	if override.VolatilityModel != nil {
		out.VolatilityModel = override.VolatilityModel
	}
	if override.VolatilityResolver != nil {
		out.VolatilityResolver = override.VolatilityResolver
	}
	return out
}

func mergeCurveOptions(shared PnLCurveOptions, own *PnLCurveOptions) PnLCurveOptions {
	if own == nil {
		return shared
	}
	out := shared
	out.PnLScenario = mergeScenario(shared.PnLScenario, own.PnLScenario)
	if own.IncludeExpirationCurve {
		out.IncludeExpirationCurve = true
	}
	if own.IncludeLegBreakdown {
		out.IncludeLegBreakdown = true
	}
	if own.IncludeGreeks {
		out.IncludeGreeks = true
	}
	if own.IncludeBreakEvens != nil {
		out.IncludeBreakEvens = own.IncludeBreakEvens
	}
	if own.IncludeStatistics != nil {
		out.IncludeStatistics = own.IncludeStatistics
	}
	if own.RootSearch != nil {
		out.RootSearch = own.RootSearch
	}
	if len(own.Spots) > 0 && own.PriceRange == nil {
		out.Spots = own.Spots
		out.PriceRange = nil
	} else if own.PriceRange != nil && len(own.Spots) == 0 {
		out.PriceRange = own.PriceRange
		out.Spots = nil
	} else {
		if len(own.Spots) > 0 {
			out.Spots = own.Spots
		}
		if own.PriceRange != nil {
			out.PriceRange = own.PriceRange
		}
	}
	return out
}

func equalFloatSlice(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// CalculatePnLCurves evaluates many independent curves into one packed []float64 slice.
func CalculatePnLCurves(items []PnLBatchItem, defaults *PnLBatchOptions) (*PnLCurveBatch, error) {
	onError := BatchErrorThrow
	var shared PnLCurveOptions
	if defaults != nil {
		if defaults.OnError != "" {
			onError = defaults.OnError
		}
		shared = defaults.PnLCurveOptions
	}
	if onError != BatchErrorThrow && onError != BatchErrorCollect {
		return nil, fmt.Errorf("Invalid batch error mode")
	}

	grids := [][]float64{}
	rangeCache := make(map[string]int)
	candidates := make(map[string][]int)

	intern := func(coords []float64) int {
		key := fmt.Sprintf("%d/%g/%g", len(coords), coords[0], coords[len(coords)-1])
		for _, idx := range candidates[key] {
			if equalFloatSlice(grids[idx], coords) {
				return idx
			}
		}
		idx := len(grids)
		grids = append(grids, coords)
		candidates[key] = append(candidates[key], idx)
		return idx
	}

	gridFor := func(opts PnLCurveOptions, v *valuation) (int, error) {
		if v == nil && len(opts.Spots) == 0 && opts.PriceRange == nil {
			return -1, nil
		}
		if len(opts.Spots) > 0 {
			coords, err := coordinates(opts.Spots, "spots", 0)
			if err != nil {
				return -1, err
			}
			return intern(coords), nil
		}
		var r PnLPriceRange
		if opts.PriceRange != nil {
			r = *opts.PriceRange
		} else {
			r = defaultRange(v)
		}
		key := fmt.Sprintf("%g/%g/%d", r.Min, r.Max, r.Points)
		if idx, ok := rangeCache[key]; ok {
			return idx, nil
		}
		coords, err := buildGrid(r)
		if err != nil {
			return -1, err
		}
		idx := intern(coords)
		rangeCache[key] = idx
		return idx, nil
	}

	formatErr := func(i int, err error) string {
		return fmt.Sprintf("Batch row %d: %s", i, err.Error())
	}

	type rowPlan struct {
		index      int
		positionID string
		v          *valuation
		options    PnLCurveOptions
		offset     int
		length     int
		gridIndex  int
		errMsg     string
	}

	size := 0
	plans := make([]rowPlan, len(items))
	for i, item := range items {
		opts := mergeCurveOptions(shared, item.Options)
		var posID string
		if item.Position != nil {
			posID = item.Position.ID
		}

		var v *valuation
		var prepErr error
		if item.Prepared != nil {
			if item.Prepared.valuation == nil {
				prepErr = fmt.Errorf("Expected a prepared FLOE position")
			} else {
				v = item.Prepared.valuation
			}
		} else if item.Position != nil && item.Market != nil {
			v, prepErr = prepareValuation(*item.Position, *item.Market)
		} else {
			prepErr = fmt.Errorf("Expected a batch item")
		}

		if prepErr == nil {
			posID = v.id
			if len(opts.Spots) > 0 && opts.PriceRange != nil {
				prepErr = fmt.Errorf("Choose spots or a price range")
			}
		}

		gridIdx := -1
		if prepErr == nil {
			gridIdx, prepErr = gridFor(opts, v)
		}

		if prepErr != nil {
			if !(len(opts.Spots) > 0 && opts.PriceRange != nil) {
				if fallbackIdx, err := gridFor(opts, nil); err == nil {
					gridIdx = fallbackIdx
				} else {
					gridIdx = -1
				}
			}
			length := 0
			if gridIdx >= 0 {
				length = len(grids[gridIdx])
			}
			offset := size
			size += length
			plans[i] = rowPlan{
				index:      i,
				positionID: posID,
				options:    opts,
				offset:     offset,
				length:     length,
				gridIndex:  gridIdx,
				errMsg:     formatErr(i, prepErr),
			}
			continue
		}

		length := len(grids[gridIdx])
		offset := size
		size += length
		plans[i] = rowPlan{
			index:      i,
			positionID: posID,
			v:          v,
			options:    opts,
			offset:     offset,
			length:     length,
			gridIndex:  gridIdx,
		}
	}

	pnlBuf := make([]float64, size)
	rows := make([]PnLBatchRow, len(plans))
	positionIDs := make([]string, len(plans))

	makeFailure := func(p rowPlan, errMsg string) PnLBatchRow {
		for k := p.offset; k < p.offset+p.length; k++ {
			pnlBuf[k] = math.NaN()
		}
		return PnLBatchRow{
			Index:      p.index,
			PositionID: p.positionID,
			Offset:     p.offset,
			Length:     p.length,
			GridIndex:  p.gridIndex,
			Error:      errMsg,
		}
	}

	for i, p := range plans {
		positionIDs[i] = p.positionID
		if p.errMsg != "" || p.v == nil {
			errMsg := p.errMsg
			if errMsg == "" {
				errMsg = fmt.Sprintf("Batch row %d: not evaluated", p.index)
			}
			if onError == BatchErrorThrow {
				return nil, fmt.Errorf("%s", errMsg)
			}
			rows[i] = makeFailure(p, errMsg)
			continue
		}

		res, err := writeCurve(p.v, p.options, grids[p.gridIndex], &compactBuffer{
			values: pnlBuf,
			offset: p.offset,
		})
		if err != nil {
			errMsg := formatErr(p.index, err)
			if onError == BatchErrorThrow {
				return nil, fmt.Errorf("%s", errMsg)
			}
			rows[i] = makeFailure(p, errMsg)
			continue
		}

		row := PnLBatchRow{
			Index:            p.index,
			PositionID:       p.positionID,
			Offset:           p.offset,
			Length:           p.length,
			GridIndex:        p.gridIndex,
			SignificantSpots: res.significantSpots,
			PnLCurveMetadata: res.meta,
		}
		if len(res.points) > 0 {
			row.Points = res.points
		}
		rows[i] = row
	}

	var pointsPerCurve *int
	if len(plans) > 0 {
		firstLen := plans[0].length
		uniform := true
		for _, p := range plans[1:] {
			if p.length != firstLen {
				uniform = false
				break
			}
		}
		if uniform {
			ppc := firstLen
			pointsPerCurve = &ppc
		}
	}

	return &PnLCurveBatch{
		Grids:          grids,
		PnL:            pnlBuf,
		Rows:           rows,
		PositionIDs:    positionIDs,
		PointsPerCurve: pointsPerCurve,
	}, nil
}
