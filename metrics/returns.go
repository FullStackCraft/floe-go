package metrics

import (
	"fmt"
	"math"

	floe "github.com/FullStackCraft/floe-go"
)

// RewardToRiskRatio computes profit / loss, returning an error when loss <= 0 or inputs are non-finite.
func RewardToRiskRatio(profit, loss float64) (float64, error) {
	p, err := finite(profit, "profit", -math.Inf(1))
	if err != nil {
		return 0, err
	}
	l, err := finite(loss, "loss", minPositiveFloat)
	if err != nil {
		return 0, err
	}
	return p / l, nil
}

// KellyFraction computes the Kelly criterion f* = p - (1 - p) / b.
// A negative fraction indicates negative expected edge. An infinite payoffRatio yields p.
func KellyFraction(probability, payoffRatio float64) (float64, error) {
	if !(probability >= 0 && probability <= 1) {
		return 0, fmt.Errorf("Invalid probability")
	}
	if !(payoffRatio > 0) {
		return 0, fmt.Errorf("Invalid payoff ratio")
	}
	return probability - (1-probability)/payoffRatio, nil
}

// CompoundingMode specifies simple or compound annualization.
type CompoundingMode string

const (
	CompoundingSimple   CompoundingMode = "simple"
	CompoundingCompound CompoundingMode = "compound"
)

// AnnualizedReturnOptions configures AnnualizedReturn.
type AnnualizedReturnOptions struct {
	Compounding CompoundingMode `json:"compounding,omitempty"`
	DaysPerYear *float64        `json:"daysPerYear,omitempty"`
}

// AnnualizedReturn annualizes a period return earned over days.
func AnnualizedReturn(periodReturn, days float64, options *AnnualizedReturnOptions) (float64, error) {
	compounding := CompoundingSimple
	daysPerYearRaw := floe.DaysPerYear
	if options != nil {
		if options.Compounding != "" {
			compounding = options.Compounding
		}
		if options.DaysPerYear != nil {
			daysPerYearRaw = *options.DaysPerYear
		}
	}
	if compounding != CompoundingSimple && compounding != CompoundingCompound {
		return 0, fmt.Errorf("Invalid compounding")
	}
	minReturn := -math.Inf(1)
	if compounding == CompoundingCompound {
		minReturn = -1
	}
	r, err := finite(periodReturn, "return", minReturn)
	if err != nil {
		return 0, err
	}
	d, err := finite(days, "days", minPositiveFloat)
	if err != nil {
		return 0, err
	}
	dpy, err := finite(daysPerYearRaw, "days per year", minPositiveFloat)
	if err != nil {
		return 0, err
	}
	var res float64
	if compounding == CompoundingSimple {
		res = (r * dpy) / d
	} else {
		res = math.Pow(1+r, dpy/d) - 1
	}
	if !isFinite(res) {
		return 0, fmt.Errorf("Annualized return overflow")
	}
	return res, nil
}
