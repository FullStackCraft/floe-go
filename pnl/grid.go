package pnl

import (
	"fmt"
	"math"
	"sort"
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

func checkCount(value int, name string, minimum int) (int, error) {
	if value < minimum {
		return 0, fmt.Errorf("Invalid %s", name)
	}
	return value, nil
}

func coordinates(values []float64, name string, minimum float64) ([]float64, error) {
	if _, err := checkCount(len(values), name, 1); err != nil {
		return nil, err
	}
	result := make([]float64, len(values))
	for i, raw := range values {
		v, err := finite(raw, name, minimum)
		if err != nil {
			return nil, err
		}
		if i > 0 && v <= result[i-1] {
			return nil, fmt.Errorf("%s must increase strictly", name)
		}
		result[i] = v
	}
	return result, nil
}

func buildGrid(r PnLPriceRange) ([]float64, error) {
	minVal, err := finite(r.Min, "range minimum", 0)
	if err != nil {
		return nil, err
	}
	maxVal, err := finite(r.Max, "range maximum", 0)
	if err != nil {
		return nil, err
	}
	if _, err := checkCount(r.Points, "grid points", 2); err != nil {
		return nil, err
	}
	if maxVal <= minVal {
		return nil, fmt.Errorf("Expected min < max")
	}
	out := make([]float64, r.Points)
	denom := float64(r.Points - 1)
	for i := 0; i < r.Points; i++ {
		if i == r.Points-1 {
			out[i] = maxVal
		} else {
			out[i] = minVal + (maxVal-minVal)*(float64(i)/denom)
		}
	}
	return out, nil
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

func sortedUniqueInt64(values []int64) []int64 {
	if len(values) == 0 {
		return []int64{}
	}
	copied := make([]int64, len(values))
	copy(copied, values)
	sort.Slice(copied, func(i, j int) bool { return copied[i] < copied[j] })
	unique := make([]int64, 0, len(copied))
	for i, v := range copied {
		if i == 0 || v != copied[i-1] {
			unique = append(unique, v)
		}
	}
	return unique
}
