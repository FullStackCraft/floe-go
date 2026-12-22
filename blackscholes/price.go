package blackscholes

import (
	"errors"
	"math"

	floe "github.com/FullStackCraft/floe-go"
)

// ErrInvalidBlackScholesParams indicates invalid or non-finite Black-Scholes inputs.
var ErrInvalidBlackScholesParams = errors.New("Invalid Black-Scholes parameters")

// ErrDiscountedPriceOverflow indicates non-finite discounted spot or strike.
var ErrDiscountedPriceOverflow = errors.New("Discounted price overflow")

// IntrinsicValue returns the payoff of one option at expiration, per unit of the underlying.
func IntrinsicValue(spot, strike float64, optionType floe.OptionType) float64 {
	if optionType == floe.Call {
		return math.Max(0, spot-strike)
	}
	return math.Max(0, strike-spot)
}

// NormalCDF computes the standard normal cumulative distribution function using
// West's rational normal-tail approximation at full double precision.
func NormalCDF(x float64) float64 {
	return normalCDF(x)
}

// West's rational normal-tail approximation preserves small OTM premiums and
// avoids subtracting two nearly equal probabilities in the negative tail.
func normalCDF(x float64) float64 {
	z := math.Abs(x)
	if z > 38 {
		if x > 0 {
			return 1
		}
		return 0
	}
	var tail float64
	if z < 7.0710678118654755 {
		numerator := (((((0.0352624965998911*z+0.700383064443688)*z+6.37396220353165)*z+33.912866078383)*z+
			112.079291497871)*z+
			221.213596169931)*z +
			220.206867912376
		denominator := ((((((0.0883883476483184*z+1.75566716318264)*z+16.064177579207)*z+86.7807322029461)*z+
			296.564248779674)*z+
			637.333633378831)*z+
			793.826512519948)*z +
			440.413735824752
		tail = (math.Exp((-z*z)/2) * numerator) / denominator
	} else {
		tail = math.Exp((-z*z)/2) / math.Sqrt(2*math.Pi) / (z + 1/(z+2/(z+3/(z+4/(z+0.65)))))
	}
	if x > 0 {
		return 1 - tail
	}
	return tail
}

func isFinite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

func nonnegative(x float64) bool {
	return x >= 0 && x < math.Inf(1)
}

// DiscountedPrice computes the fast-path European option price where s is the
// dividend-discounted spot, k is the rate-discounted strike, and deviation is sigma * sqrt(T).
func DiscountedPrice(s, k, deviation float64, optionType floe.OptionType) (float64, error) {
	if !isFinite(s) || !isFinite(k) {
		return 0, ErrDiscountedPriceOverflow
	}
	if deviation == 0 || s == 0 || k == 0 {
		return IntrinsicValue(s, k, optionType), nil
	}
	half := deviation / 2
	center := math.Log(s/k) / deviation
	sign := 1.0
	if optionType == floe.Put {
		sign = -1.0
	}
	return math.Max(
		IntrinsicValue(s, k, optionType),
		sign*(s*normalCDF(sign*(center+half))-k*normalCDF(sign*(center-half))),
	), nil
}

// BlackScholesPrice computes the European Black-Scholes-Merton premium per unit of the
// underlying at full double precision without Greeks or rounding, returning an error
// on invalid or non-finite inputs.
func BlackScholesPrice(params floe.BlackScholesParams) (float64, error) {
	spot := params.Spot
	strike := params.Strike
	t := params.TimeToExpiry
	vol := params.Volatility
	r := params.RiskFreeRate
	q := params.DividendYield
	optType := params.OptionType

	if !nonnegative(spot) ||
		!(strike > 0 && strike < math.Inf(1)) ||
		!nonnegative(t) ||
		!nonnegative(vol) ||
		!isFinite(r) ||
		!isFinite(q) ||
		(optType != floe.Call && optType != floe.Put) {
		return 0, ErrInvalidBlackScholesParams
	}
	if t == 0 {
		return IntrinsicValue(spot, strike, optType), nil
	}
	return DiscountedPrice(
		spot*math.Exp(-q*t),
		strike*math.Exp(-r*t),
		vol*math.Sqrt(t),
		optType,
	)
}
