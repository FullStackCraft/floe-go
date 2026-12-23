// Package price computes terminal underlying price probability densities,
// CDFs, and expected-move intervals under lognormal, Gaussian, and
// Breeden-Litzenberger option-implied models.
package price

import (
	"fmt"
	"math"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
	"github.com/FullStackCraft/floe-go/pnl"
	"github.com/FullStackCraft/floe-go/statistics"
)

const (
	minPositiveFloat = math.SmallestNonzeroFloat64
	float64Epsilon   = 2.220446049250313e-16
)

// PriceMarketContext is an alias for pnl.PnLMarketContext.
type PriceMarketContext = pnl.PnLMarketContext

// PriceRange is an alias for pnl.PnLPriceRange.
type PriceRange = pnl.PnLPriceRange

// PriceModelKind identifies the terminal price distribution model.
type PriceModelKind string

const (
	ModelGaussian  PriceModelKind = "gaussian"
	ModelLognormal PriceModelKind = "lognormal"
	ModelImplied   PriceModelKind = "implied"
)

// PriceModel selects a parametric (gaussian/lognormal) or option-implied distribution.
type PriceModel struct {
	Kind        PriceModelKind          `json:"kind"`
	Drift       *float64                `json:"drift,omitempty"`
	CallOptions []floe.NormalizedOption `json:"callOptions,omitempty"`
}

// PriceCurveOptions configures CalculatePriceCurve.
type PriceCurveOptions struct {
	EvaluationTimestamp int64       `json:"evaluationTimestamp"`
	Model               *PriceModel `json:"model,omitempty"`
	Volatility          *float64    `json:"volatility,omitempty"`
	Spots               []float64   `json:"spots,omitempty"`
	PriceRange          *PriceRange `json:"priceRange,omitempty"`
}

// PricePoint holds terminal density per price unit and CDF at one underlying price.
type PricePoint struct {
	Spot    float64 `json:"spot"`
	Density float64 `json:"density"`
	CDF     float64 `json:"cdf"`
}

// PriceInterval holds an equal-tail central probability interval.
type PriceInterval struct {
	Lower       float64 `json:"lower"`
	Upper       float64 `json:"upper"`
	Probability float64 `json:"probability"`
}

// ExpectedMoves holds central 1-sigma, 2-sigma, and 3-sigma intervals.
type ExpectedMoves struct {
	OneSigma   PriceInterval `json:"oneSigma"`
	TwoSigma   PriceInterval `json:"twoSigma"`
	ThreeSigma PriceInterval `json:"threeSigma"`
}

// PriceDiagnostics reports metadata from the Breeden-Litzenberger implied estimator.
type PriceDiagnostics struct {
	RawMass        float64 `json:"rawMass"`
	ClippedStrikes int     `json:"clippedStrikes"`
	MinStrike      float64 `json:"minStrike"`
	MaxStrike      float64 `json:"maxStrike"`
}

// PriceCurveResult holds the computed terminal distribution and expected-move summary.
type PriceCurveResult struct {
	Model               PriceModelKind    `json:"model"`
	CurrentSpot         float64           `json:"currentSpot"`
	AsOfTimestamp       int64             `json:"asOfTimestamp"`
	EvaluationTimestamp int64             `json:"evaluationTimestamp"`
	PriceRange          PriceRange        `json:"priceRange"`
	Points              []PricePoint      `json:"points"`
	Mean                float64           `json:"mean"`
	Median              float64           `json:"median"`
	StandardDeviation   float64           `json:"standardDeviation"`
	CoveredProbability  float64           `json:"coveredProbability"`
	ExpectedMoves       ExpectedMoves     `json:"expectedMoves"`
	Volatility          *float64          `json:"volatility,omitempty"`
	Drift               *float64          `json:"drift,omitempty"`
	Diagnostics         *PriceDiagnostics `json:"diagnostics,omitempty"`
}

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

func coordinates(values []float64, name string, minimum float64) ([]float64, error) {
	if len(values) < 1 {
		return nil, fmt.Errorf("Invalid %s", name)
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

func buildGrid(r PriceRange) ([]float64, error) {
	minVal, err := finite(r.Min, "range minimum", 0)
	if err != nil {
		return nil, err
	}
	maxVal, err := finite(r.Max, "range maximum", 0)
	if err != nil {
		return nil, err
	}
	if r.Points < 2 {
		return nil, fmt.Errorf("Invalid grid points")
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

type resolvedDistribution struct {
	model       PriceModelKind
	volatility  *float64
	drift       *float64
	diagnostics *PriceDiagnostics
	mean        float64
	stdDev      float64
	at          func(z float64) float64
	sample      func(x float64) PricePoint
}

func resolveDistribution(market PriceMarketContext, options PriceCurveOptions, years float64) (*resolvedDistribution, error) {
	spot := market.Spot
	riskFreeRate := market.RiskFreeRate
	model := options.Model

	if model != nil && model.Kind == ModelImplied {
		d, err := buildImplied(model.CallOptions, options.EvaluationTimestamp, math.Exp(riskFreeRate*years))
		if err != nil {
			return nil, err
		}
		diag := d.diagnostics
		return &resolvedDistribution{
			model:       ModelImplied,
			diagnostics: &diag,
			mean:        d.mean,
			stdDev:      d.stdDev,
			at: func(z float64) float64 {
				return d.quantile(blackscholes.NormalCDF(z))
			},
			sample: d.sample,
		}, nil
	}

	kind := ModelLognormal
	if model != nil && model.Kind != "" {
		kind = model.Kind
	}
	if kind != ModelGaussian && kind != ModelLognormal {
		return nil, fmt.Errorf("Unknown price model")
	}
	if options.Volatility == nil {
		return nil, fmt.Errorf("Invalid volatility")
	}
	vol, err := finite(*options.Volatility, "volatility", minPositiveFloat)
	if err != nil {
		return nil, err
	}
	driftVal := 0.0
	if model != nil && model.Drift != nil {
		driftVal, err = finite(*model.Drift, "drift", -math.Inf(1))
		if err != nil {
			return nil, err
		}
	}

	if kind == ModelGaussian {
		mean := spot * (1 + driftVal*years)
		stdDev := spot * vol * math.Sqrt(years)
		return &resolvedDistribution{
			model:      kind,
			volatility: &vol,
			drift:      &driftVal,
			mean:       mean,
			stdDev:     stdDev,
			at: func(z float64) float64 {
				return mean + stdDev*z
			},
			sample: func(x float64) PricePoint {
				z := (x - mean) / stdDev
				return PricePoint{
					Spot:    x,
					Density: statistics.NormalPDF(z) / stdDev,
					CDF:     blackscholes.NormalCDF(z),
				}
			},
		}, nil
	}

	// Lognormal: default drift is 0 (matching TypeScript src/price/index.ts).
	mean := spot * math.Exp(driftVal*years)
	deviation := vol * math.Sqrt(years)
	if !isFinite(mean) || !isFinite(deviation) {
		return nil, fmt.Errorf("Price distribution overflow")
	}
	stdDev := mean * math.Sqrt(math.Expm1(deviation*deviation))
	return &resolvedDistribution{
		model:      kind,
		volatility: &vol,
		drift:      &driftVal,
		mean:       mean,
		stdDev:     stdDev,
		at: func(z float64) float64 {
			return mean * math.Exp(deviation*z-(deviation*deviation)/2)
		},
		sample: func(x float64) PricePoint {
			if x == 0 {
				return PricePoint{Spot: x, Density: 0, CDF: 0}
			}
			z := (math.Log(x/mean) + (deviation*deviation)/2) / deviation
			return PricePoint{
				Spot:    x,
				Density: statistics.NormalPDF(z) / (x * deviation),
				CDF:     blackscholes.NormalCDF(z),
			}
		},
	}, nil
}

// CalculatePriceCurve computes terminal price density per price unit, CDF,
// moments, and equal-tail expected-move intervals at EvaluationTimestamp.
// Timestamps are Unix milliseconds; rates and volatilities are annualized decimals.
func CalculatePriceCurve(market PriceMarketContext, options PriceCurveOptions) (*PriceCurveResult, error) {
	spot, err := finite(market.Spot, "spot", minPositiveFloat)
	if err != nil {
		return nil, err
	}
	if _, err := finite(market.RiskFreeRate, "risk-free rate", -math.Inf(1)); err != nil {
		return nil, err
	}
	years := float64(options.EvaluationTimestamp-market.AsOfTimestamp) / floe.MillisecondsPerYear
	if _, err := finite(years, "time horizon (must be positive)", minPositiveFloat); err != nil {
		return nil, err
	}
	if options.Spots != nil && options.PriceRange != nil {
		return nil, fmt.Errorf("Choose spots or a price range")
	}

	dist, err := resolveDistribution(market, options, years)
	if err != nil {
		return nil, err
	}
	if _, err := finite(dist.mean, "mean", -math.Inf(1)); err != nil {
		return nil, err
	}
	if _, err := finite(dist.stdDev, "standard deviation", minPositiveFloat); err != nil {
		return nil, err
	}

	makeInterval := func(z float64) (PriceInterval, error) {
		lower, err := finite(dist.at(-z), "lower quantile", -math.Inf(1))
		if err != nil {
			return PriceInterval{}, err
		}
		upper, err := finite(dist.at(z), "upper quantile", -math.Inf(1))
		if err != nil {
			return PriceInterval{}, err
		}
		return PriceInterval{
			Lower:       lower,
			Upper:       upper,
			Probability: 1 - 2*blackscholes.NormalCDF(-z),
		}, nil
	}

	oneSigma, err := makeInterval(1)
	if err != nil {
		return nil, err
	}
	twoSigma, err := makeInterval(2)
	if err != nil {
		return nil, err
	}
	threeSigma, err := makeInterval(3)
	if err != nil {
		return nil, err
	}
	expectedMoves := ExpectedMoves{
		OneSigma:   oneSigma,
		TwoSigma:   twoSigma,
		ThreeSigma: threeSigma,
	}

	var xs []float64
	if options.Spots != nil {
		xs, err = coordinates(options.Spots, "spots", 0)
	} else if options.PriceRange != nil {
		xs, err = buildGrid(*options.PriceRange)
	} else {
		var r PriceRange
		if dist.model == ModelImplied {
			r = PriceRange{
				Min:    dist.diagnostics.MinStrike,
				Max:    dist.diagnostics.MaxStrike,
				Points: 500,
			}
		} else {
			r = PriceRange{
				Min:    math.Max(0, expectedMoves.ThreeSigma.Lower),
				Max:    math.Max(spot*float64Epsilon, expectedMoves.ThreeSigma.Upper),
				Points: 500,
			}
		}
		xs, err = buildGrid(r)
	}
	if err != nil {
		return nil, err
	}

	points := make([]PricePoint, len(xs))
	for i, x := range xs {
		points[i] = dist.sample(x)
	}
	last := len(points) - 1
	return &PriceCurveResult{
		Model:               dist.model,
		CurrentSpot:         spot,
		AsOfTimestamp:       market.AsOfTimestamp,
		EvaluationTimestamp: options.EvaluationTimestamp,
		Mean:                dist.mean,
		Median:              dist.at(0),
		StandardDeviation:   dist.stdDev,
		ExpectedMoves:       expectedMoves,
		Points:              points,
		PriceRange: PriceRange{
			Min:    xs[0],
			Max:    xs[last],
			Points: len(xs),
		},
		CoveredProbability: points[last].CDF - points[0].CDF,
		Volatility:         dist.volatility,
		Drift:              dist.drift,
		Diagnostics:        dist.diagnostics,
	}, nil
}
