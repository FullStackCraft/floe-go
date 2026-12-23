package price

import (
	"fmt"
	"math"
	"sort"

	floe "github.com/FullStackCraft/floe-go"
)

type impliedDist struct {
	strikes     []float64
	density     []float64
	cumulative  []float64
	mean        float64
	stdDev      float64
	diagnostics PriceDiagnostics
}

func (d *impliedDist) sample(spot float64) PricePoint {
	last := len(d.strikes) - 1
	if spot <= d.strikes[0] {
		return PricePoint{Spot: spot, Density: 0, CDF: 0}
	}
	if spot >= d.strikes[last] {
		return PricePoint{Spot: spot, Density: 0, CDF: 1}
	}
	lo, hi := 0, last
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if d.strikes[mid] <= spot {
			lo = mid
		} else {
			hi = mid
		}
	}
	dx := spot - d.strikes[lo]
	t := dx / (d.strikes[hi] - d.strikes[lo])
	value := (1-t)*d.density[lo] + t*d.density[hi]
	cdf := math.Min(d.cumulative[hi], d.cumulative[lo]+(dx*(d.density[lo]+value))/2)
	return PricePoint{Spot: spot, Density: value, CDF: cdf}
}

func (d *impliedDist) quantile(p float64) float64 {
	lo := d.strikes[0]
	hi := d.strikes[len(d.strikes)-1]
	for i := 0; i < 64; i++ {
		mid := lo + (hi-lo)/2
		if d.sample(mid).CDF < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// buildImplied computes a continuous, piecewise-linear Breeden-Litzenberger
// risk-neutral density estimate on observed call strikes.
func buildImplied(calls []floe.NormalizedOption, expiry int64, discountInverse float64) (*impliedDist, error) {
	if len(calls) < 3 {
		return nil, fmt.Errorf("Expected at least three call options")
	}
	chain := make([]floe.NormalizedOption, len(calls))
	copy(chain, calls)
	sort.SliceStable(chain, func(i, j int) bool {
		return chain[i].Strike < chain[j].Strike
	})

	n := len(chain)
	strikes := make([]float64, n)
	mids := make([]float64, n)
	for i, c := range chain {
		s, err := finite(c.Strike, "strike", minPositiveFloat)
		if err != nil {
			return nil, err
		}
		strikes[i] = s
		if c.OptionType != floe.Call || c.Underlying != chain[0].Underlying || c.ExpirationTimestamp != expiry {
			return nil, fmt.Errorf("Expected calls on one underlying matching evaluationTimestamp")
		}
		if i > 0 && strikes[i] == strikes[i-1] {
			return nil, fmt.Errorf("Expected distinct strikes")
		}
		bid, err := finite(c.Bid, "bid", 0)
		if err != nil {
			return nil, err
		}
		ask, err := finite(c.Ask, "ask", math.Max(bid, minPositiveFloat))
		if err != nil {
			return nil, err
		}
		mids[i] = bid + (ask-bid)/2
	}

	last := n - 1
	clippedStrikes := 0
	density := make([]float64, n)
	for i := 1; i < last; i++ {
		x := strikes[i]
		right := (mids[i+1] - mids[i]) / (strikes[i+1] - x)
		left := (mids[i] - mids[i-1]) / (x - strikes[i-1])
		curvature := (2 * (right - left)) / (strikes[i+1] - strikes[i-1])
		if curvature < 0 {
			clippedStrikes++
		}
		density[i] = math.Max(0, curvature) * discountInverse
	}

	cumulative := make([]float64, n)
	for i := 0; i < last; i++ {
		cumulative[i+1] = cumulative[i] + ((strikes[i+1]-strikes[i])*(density[i]+density[i+1]))/2
	}

	rawMass, err := finite(cumulative[last], "implied probability mass", minPositiveFloat)
	if err != nil {
		return nil, err
	}
	for i := 0; i <= last; i++ {
		density[i] /= rawMass
		cumulative[i] /= rawMass
	}

	moment := func(center float64, k int) float64 {
		sum := 0.0
		for i := 0; i < last; i++ {
			a := strikes[i] - center
			b := strikes[i+1] - center
			h := strikes[i+1] - strikes[i]
			l := density[i]
			r := density[i+1]
			if k == 1 {
				sum += (h * (l*(2*a+b) + r*(a+2*b))) / 6
			} else {
				sum += (h * (l*(3*a*a+2*a*b+b*b) + r*(a*a+2*a*b+3*b*b))) / 12
			}
		}
		return sum
	}

	mean := moment(0, 1)
	variance := moment(mean, 2)
	return &impliedDist{
		strikes:    strikes,
		density:    density,
		cumulative: cumulative,
		mean:       mean,
		stdDev:     math.Sqrt(variance),
		diagnostics: PriceDiagnostics{
			RawMass:        rawMass,
			ClippedStrikes: clippedStrikes,
			MinStrike:      strikes[0],
			MaxStrike:      strikes[last],
		},
	}, nil
}
