package pnl

import (
	"fmt"
	"math"
)

func parseAxis(input PnLScenarioAxis) (PnLScenarioAxis, error) {
	switch input.Dimension {
	case DimensionSpot, DimensionTime, DimensionVolatilityShift:
	default:
		return PnLScenarioAxis{}, fmt.Errorf("Invalid axis dimension")
	}
	minVal := -math.Inf(1)
	if input.Dimension == DimensionSpot {
		minVal = 0
	}
	vals, err := coordinates(input.Values, string(input.Dimension), minVal)
	if err != nil {
		return PnLScenarioAxis{}, err
	}
	return PnLScenarioAxis{
		Dimension: input.Dimension,
		Values:    vals,
	}, nil
}

func computeSurface(v *valuation, options PnLSurfaceOptions) (*PnLSurfaceResult, error) {
	x, err := parseAxis(options.X)
	if err != nil {
		return nil, err
	}
	y, err := parseAxis(options.Y)
	if err != nil {
		return nil, err
	}
	if x.Dimension == y.Dimension {
		return nil, fmt.Errorf("Duplicate surface dimensions")
	}

	rawSpot := v.market.spot
	if options.Spot != nil {
		rawSpot = *options.Spot
	}
	fixedSpot, err := finite(rawSpot, "spot", 0)
	if err != nil {
		return nil, err
	}

	width := len(x.Values)
	height := len(y.Values)
	pnlBuf := make([]float64, width*height)
	minPnL := math.Inf(1)
	maxPnL := math.Inf(-1)

	transpose := y.Dimension == DimensionSpot
	outer, inner := y, x
	if transpose {
		outer, inner = x, y
	}

	metaScenario := options.PnLScenario
	var metaEvalOverride *float64
	if x.Dimension == DimensionTime {
		t0 := x.Values[0]
		metaEvalOverride = &t0
	} else if y.Dimension == DimensionTime {
		t0 := y.Values[0]
		metaEvalOverride = &t0
	}
	if x.Dimension == DimensionVolatilityShift {
		metaScenario.VolatilityShift = x.Values[0]
	} else if y.Dimension == DimensionVolatilityShift {
		metaScenario.VolatilityShift = y.Values[0]
	}

	metaSlice, err := v.compile(metaScenario, metaEvalOverride)
	if err != nil {
		return nil, err
	}
	metadata := metaSlice.metadata

	scenario := options.PnLScenario
	var evalOverride *float64
	setAxisValue := func(dim PnLScenarioDimension, val float64) {
		switch dim {
		case DimensionTime:
			v := val
			evalOverride = &v
		case DimensionVolatilityShift:
			scenario.VolatilityShift = val
		case DimensionSpot:
			v := val
			scenario.Spot = &v
		}
	}

	for i, outerVal := range outer.Values {
		setAxisValue(outer.Dimension, outerVal)
		var slice *compiledSlice
		if inner.Dimension == DimensionSpot {
			slice, err = v.compile(scenario, evalOverride)
			if err != nil {
				return nil, err
			}
		}
		for j, innerVal := range inner.Values {
			var val float64
			if slice != nil {
				val, err = slice.pnl(innerVal)
				if err != nil {
					return nil, err
				}
			} else {
				setAxisValue(inner.Dimension, innerVal)
				s, err := v.compile(scenario, evalOverride)
				if err != nil {
					return nil, err
				}
				val, err = s.pnl(fixedSpot)
				if err != nil {
					return nil, err
				}
			}
			idx := i*width + j
			if transpose {
				idx = j*width + i
			}
			pnlBuf[idx] = val
			if val < minPnL {
				minPnL = val
			}
			if val > maxPnL {
				maxPnL = val
			}
		}
	}

	return &PnLSurfaceResult{
		X:         x,
		Y:         y,
		Width:     width,
		Height:    height,
		PnL:       pnlBuf,
		MinPnL:    minPnL,
		MaxPnL:    maxPnL,
		Scenario:  metadata,
		FixedSpot: fixedSpot,
	}, nil
}
