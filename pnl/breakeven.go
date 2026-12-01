package pnl

import "math"

func floatSign(x float64) int {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return 0
}

// numericalRoots refines sign changes and local extrema independently of rendering resolution.
func numericalRoots(
	value func(s float64) (float64, error),
	minVal float64,
	maxVal float64,
	anchors []float64,
	options *PnLRootSearch,
) (PnLBreakEvens, error) {
	samplesRaw := 129
	spotTolRaw := 1e-8
	pnlTolRaw := 1e-7

	if options != nil {
		if options.Min != nil {
			minVal = *options.Min
		}
		if options.Max != nil {
			maxVal = *options.Max
		}
		if options.Samples != nil {
			samplesRaw = *options.Samples
		}
		if options.SpotTolerance != nil {
			spotTolRaw = *options.SpotTolerance
		}
		if options.PnLTolerance != nil {
			pnlTolRaw = *options.PnLTolerance
		}
	}

	samples, err := checkCount(samplesRaw, "root samples", 3)
	if err != nil {
		return PnLBreakEvens{}, err
	}
	xtol, err := finite(spotTolRaw, "spot tolerance", minPositiveFloat)
	if err != nil {
		return PnLBreakEvens{}, err
	}
	ytol, err := finite(pnlTolRaw, "P&L tolerance", minPositiveFloat)
	if err != nil {
		return PnLBreakEvens{}, err
	}

	baseGrid, err := buildGrid(PnLPriceRange{Min: minVal, Max: maxVal, Points: samples})
	if err != nil {
		return PnLBreakEvens{}, err
	}
	combined := make([]float64, 0, len(baseGrid)+len(anchors))
	combined = append(combined, baseGrid...)
	for _, s := range anchors {
		if s >= minVal && s <= maxVal {
			combined = append(combined, s)
		}
	}
	xs := sortedUnique(combined)

	ys := make([]float64, len(xs))
	for i, x := range xs {
		y, err := value(x)
		if err != nil {
			return PnLBreakEvens{}, err
		}
		ys[i] = y
	}

	converged := true
	var found []float64

	bracket := func(a, b, fa, fb float64) error {
		if fa == 0 || fb == 0 || floatSign(fa) == floatSign(fb) {
			return nil
		}
		for i := 0; i < 100; i++ {
			mid := a + (b-a)/2
			if mid == a || mid == b {
				break
			}
			fm, err := value(mid)
			if err != nil {
				return err
			}
			if fm == 0 {
				found = append(found, mid)
				return nil
			}
			if floatSign(fa) == floatSign(fm) {
				a = mid
				fa = fm
			} else {
				b = mid
				fb = fm
			}
			if b-a <= xtol && math.Min(math.Abs(fa), math.Abs(fb)) <= ytol {
				break
			}
		}
		if math.Min(math.Abs(fa), math.Abs(fb)) <= ytol {
			if math.Abs(fa) < math.Abs(fb) {
				found = append(found, a)
			} else {
				found = append(found, b)
			}
		} else {
			converged = false
		}
		return nil
	}

	for i := 0; i < len(xs); i++ {
		prevNonZero := i == 0 || ys[i-1] != 0
		nextNonZero := i == len(xs)-1 || ys[i+1] != 0
		if ys[i] == 0 && prevNonZero && nextNonZero {
			found = append(found, xs[i])
		}
		if i > 0 {
			if err := bracket(xs[i-1], xs[i], ys[i-1], ys[i]); err != nil {
				return PnLBreakEvens{}, err
			}
		}
		if i == 0 || i == len(xs)-1 {
			continue
		}
		left := ys[i] - ys[i-1]
		right := ys[i+1] - ys[i]
		if !(left*right < 0) {
			continue
		}
		sign := -1.0
		if left < 0 {
			sign = 1.0
		}
		a := xs[i-1]
		b := xs[i+1]
		for j := 0; j < 100 && b-a > xtol; j++ {
			u := a + (b-a)/3
			v := b - (b-a)/3
			vu, err := value(u)
			if err != nil {
				return PnLBreakEvens{}, err
			}
			vv, err := value(v)
			if err != nil {
				return PnLBreakEvens{}, err
			}
			if sign*vu <= sign*vv {
				b = v
			} else {
				a = u
			}
		}
		x := (a + b) / 2
		y, err := value(x)
		if err != nil {
			return PnLBreakEvens{}, err
		}
		if math.Abs(y) <= ytol {
			found = append(found, x)
		} else {
			if err := bracket(xs[i-1], x, ys[i-1], y); err != nil {
				return PnLBreakEvens{}, err
			}
			if err := bracket(x, xs[i+1], y, ys[i+1]); err != nil {
				return PnLBreakEvens{}, err
			}
		}
	}

	sortedFound := sortedUnique(found)
	prices := make([]float64, 0, len(sortedFound))
	for i, x := range sortedFound {
		if i == 0 || x-sortedFound[i-1] > 4*xtol {
			prices = append(prices, x)
		}
	}

	domainMax := maxVal
	return PnLBreakEvens{
		Prices:    prices,
		Ranges:    []PnLRegion{},
		Domain:    PnLRegion{Min: minVal, Max: &domainMax},
		Method:    MethodNumerical,
		Complete:  false,
		Converged: converged,
	}, nil
}
