package metrics

import (
	"fmt"
	"math"
)

// ProbabilityOfFinishingAbove returns P(S_T > price), equal to N(d2) under risk-neutral drift.
func ProbabilityOfFinishingAbove(price float64, params LognormalPriceParams) (float64, error) {
	d, err := buildLognormal(params)
	if err != nil {
		return 0, err
	}
	p, err := finite(price, "price", 0)
	if err != nil {
		return 0, err
	}
	return distMass(d, p, math.Inf(1)), nil
}

// ProbabilityOfFinishingBelow returns P(S_T < price), equal to N(-d2) under risk-neutral drift.
func ProbabilityOfFinishingBelow(price float64, params LognormalPriceParams) (float64, error) {
	d, err := buildLognormal(params)
	if err != nil {
		return 0, err
	}
	p, err := finite(price, "price", 0)
	if err != nil {
		return 0, err
	}
	return distMass(d, 0, p), nil
}

// ProbabilityOfFinishingBetween returns P(lower < S_T < upper). upper may be +Inf.
func ProbabilityOfFinishingBetween(lower, upper float64, params LognormalPriceParams) (float64, error) {
	low, err := finite(lower, "lower price", 0)
	if err != nil {
		return 0, err
	}
	if !(upper > low) {
		return 0, fmt.Errorf("Expected lower < upper")
	}
	d, err := buildLognormal(params)
	if err != nil {
		return 0, err
	}
	return distMass(d, low, upper), nil
}
