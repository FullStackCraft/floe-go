// Package metrics provides lognormal finishing probabilities, textbook return
// and Kelly sizing primitives, position-level trade metrics, and strategy-based
// Regulation T / Cboe Rule 10.3 margin calculations.
package metrics

import (
	"fmt"
	"math"
	"sort"

	"github.com/FullStackCraft/floe-go/blackscholes"
)

const minPositiveFloat = math.SmallestNonzeroFloat64

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func finite(value float64, name string, minimum float64) (float64, error) {
	if !isFinite(value) || value < minimum {
		return 0, fmt.Errorf("Invalid %s", name)
	}
	if value == 0 {
		return 0, nil
	}
	return value, nil
}

func sortedUnique(values []float64) []float64 {
	if len(values) == 0 {
		return []float64{}
	}
	copied := make([]float64, len(values))
	for i, v := range values {
		if v == 0 {
			copied[i] = 0
		} else {
			copied[i] = v
		}
	}
	sort.Float64s(copied)
	unique := make([]float64, 0, len(copied))
	for i, v := range copied {
		if i == 0 || v != copied[i-1] {
			unique = append(unique, v)
		}
	}
	return unique
}

// LognormalPriceParams defines a lognormal underlying price distribution at a horizon.
// Volatility, RiskFreeRate, DividendYield, and Drift are annualized decimals; TimeToExpiry is in years.
type LognormalPriceParams struct {
	Spot          float64  `json:"spot"`
	Volatility    float64  `json:"volatility"`
	TimeToExpiry  float64  `json:"timeToExpiry"`
	RiskFreeRate  float64  `json:"riskFreeRate"`
	DividendYield float64  `json:"dividendYield,omitempty"`
	Drift         *float64 `json:"drift,omitempty"`
}

type lognormalDist struct {
	mean      float64
	deviation float64
}

func buildLognormal(params LognormalPriceParams) (lognormalDist, error) {
	spot, err := finite(params.Spot, "spot", 0)
	if err != nil {
		return lognormalDist{}, err
	}
	vol, err := finite(params.Volatility, "volatility", 0)
	if err != nil {
		return lognormalDist{}, err
	}
	years, err := finite(params.TimeToExpiry, "time to expiry", 0)
	if err != nil {
		return lognormalDist{}, err
	}
	rate, err := finite(params.RiskFreeRate, "interest rate", -math.Inf(1))
	if err != nil {
		return lognormalDist{}, err
	}
	divYield, err := finite(params.DividendYield, "dividend yield", -math.Inf(1))
	if err != nil {
		return lognormalDist{}, err
	}
	drift := rate - divYield
	if params.Drift != nil {
		drift, err = finite(*params.Drift, "drift", -math.Inf(1))
		if err != nil {
			return lognormalDist{}, err
		}
	}
	mean := spot * math.Exp(drift*years)
	deviation := vol * math.Sqrt(years)
	if !isFinite(mean) || !isFinite(deviation) {
		return lognormalDist{}, fmt.Errorf("Price distribution overflow")
	}
	return lognormalDist{mean: mean, deviation: deviation}, nil
}

// Phi(a) - Phi(b) for a >= b, evaluated in whichever tail preserves precision.
func normalBand(a, b float64) float64 {
	if b >= 0 {
		return blackscholes.NormalCDF(-b) - blackscholes.NormalCDF(-a)
	}
	if a <= 0 {
		return blackscholes.NormalCDF(a) - blackscholes.NormalCDF(b)
	}
	return 1 - blackscholes.NormalCDF(-a) - blackscholes.NormalCDF(b)
}

func distLevel(d lognormalDist, k, shift float64) float64 {
	if k <= 0 {
		return math.Inf(1)
	}
	if math.IsInf(k, 1) {
		return math.Inf(-1)
	}
	return math.Log(d.mean/k)/d.deviation + shift
}

func within(x, lower, upper float64) bool {
	return (lower <= 0 || x > lower) && x < upper
}

// distMass computes P(lower < S_T < upper), where upper may be +Inf.
func distMass(d lognormalDist, lower, upper float64) float64 {
	if !(upper > lower) {
		return 0
	}
	if d.deviation == 0 || d.mean == 0 {
		if within(d.mean, lower, upper) {
			return 1
		}
		return 0
	}
	half := d.deviation / 2
	return normalBand(distLevel(d, lower, -half), distLevel(d, upper, -half))
}

// partialMean computes E[S_T * 1{lower < S_T < upper}].
func partialMean(d lognormalDist, lower, upper float64) float64 {
	if !(upper > lower) {
		return 0
	}
	if d.deviation == 0 || d.mean == 0 {
		if within(d.mean, lower, upper) {
			return d.mean
		}
		return 0
	}
	half := d.deviation / 2
	return d.mean * normalBand(distLevel(d, lower, half), distLevel(d, upper, half))
}

func priceAt(d lognormalDist, z float64) float64 {
	return d.mean * math.Exp(d.deviation*z-(d.deviation*d.deviation)/2)
}

func quantileOf(d lognormalDist, price float64) float64 {
	return (math.Log(price/d.mean) + (d.deviation*d.deviation)/2) / d.deviation
}
