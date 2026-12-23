package price

import (
	"math"
	"testing"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
	"github.com/FullStackCraft/floe-go/pnl"
)

func assertClose(t *testing.T, got, want, tol float64, label string) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s: got %.10g, want %.10g (diff %.3g > tol %.3g)", label, got, want, math.Abs(got-want), tol)
	}
}

func makeCall(strike float64, evaluationTimestamp int64) floe.NormalizedOption {
	bid := blackscholes.BlackScholes(floe.BlackScholesParams{
		Spot:         100,
		Strike:       strike,
		OptionType:   floe.Call,
		TimeToExpiry: 1,
		Volatility:   0.2,
		RiskFreeRate: 0.04,
	})
	return floe.NormalizedOption{
		Strike:              strike,
		Bid:                 bid,
		Ask:                 bid,
		ExpirationTimestamp: evaluationTimestamp,
		OptionType:          floe.Call,
		Underlying:          "TEST",
	}
}

func TestOneYearAnalyticalFixturesAndEqualTails(t *testing.T) {
	market := PriceMarketContext{Spot: 100, AsOfTimestamp: 0, RiskFreeRate: 0.04}
	evalTS := int64(365 * 86_400_000)
	vol := 0.2
	drift := 0.05

	g, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Volatility:          &vol,
		Model:               &PriceModel{Kind: ModelGaussian, Drift: &drift},
		Spots:               []float64{85, 105, 125},
	})
	if err != nil {
		t.Fatalf("gaussian: %v", err)
	}
	assertClose(t, g.Mean, 105, 1e-12, "g.mean")
	assertClose(t, g.StandardDeviation, 20, 1e-12, "g.stdDev")
	assertClose(t, g.Points[1].Density, 0.019947114, 1e-8, "g.points[1].density")
	assertClose(t, g.Points[0].CDF, 0.158655254, 1e-8, "g.points[0].cdf")
	assertClose(t, g.CoveredProbability, 0.682689492, 1e-8, "g.covered")

	l, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Volatility:          &vol,
		Spots:               []float64{0, 100},
	})
	if err != nil {
		t.Fatalf("lognormal: %v", err)
	}
	if l.Model != ModelLognormal {
		t.Fatalf("expected lognormal model, got %q", l.Model)
	}
	if l.Points[0] != (PricePoint{Spot: 0, Density: 0, CDF: 0}) {
		t.Fatalf("unexpected zero point: %+v", l.Points[0])
	}
	assertClose(t, l.Mean, 100, 1e-12, "l.mean")
	assertClose(t, l.Median, 98.01986733, 1e-7, "l.median")
	assertClose(t, l.StandardDeviation, 20.20167671, 1e-7, "l.stdDev")
	assertClose(t, l.Points[1].Density, 0.019847627, 1e-8, "l.points[1].density")
	assertClose(t, l.Points[1].CDF, 0.539827837, 1e-8, "l.points[1].cdf")
	assertClose(t, l.ExpectedMoves.OneSigma.Lower, 80.25188, 1e-4, "l.1s.lower")
	assertClose(t, l.ExpectedMoves.OneSigma.Upper, 119.72174, 1e-4, "l.1s.upper")

	def, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Volatility:          &vol,
	})
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if len(def.Points) != 500 {
		t.Fatalf("expected 500 default points, got %d", len(def.Points))
	}
	if def.ExpectedMoves != l.ExpectedMoves {
		t.Fatalf("expectedMoves mismatch: %+v vs %+v", def.ExpectedMoves, l.ExpectedMoves)
	}
}

func TestIntegrationAndRanges(t *testing.T) {
	market := PriceMarketContext{Spot: 100, AsOfTimestamp: 0, RiskFreeRate: 0.04}
	evalTS := int64(365 * 86_400_000)
	vol := 0.2

	for _, kind := range []PriceModelKind{ModelGaussian, ModelLognormal} {
		d, err := CalculatePriceCurve(market, PriceCurveOptions{
			EvaluationTimestamp: evalTS,
			Volatility:          &vol,
			Model:               &PriceModel{Kind: kind},
			PriceRange:          &PriceRange{Min: 0, Max: 400, Points: 4001},
		})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		area := 0.0
		for i := 1; i < len(d.Points); i++ {
			area += (d.Points[i].Density + d.Points[i-1].Density) * 0.05
			if d.Points[i].CDF < d.Points[i-1].CDF {
				t.Fatalf("%s CDF decreased at %d", kind, i)
			}
		}
		assertClose(t, area, 1, 1e-5, string(kind)+".area")

		for _, iv := range []PriceInterval{d.ExpectedMoves.OneSigma, d.ExpectedMoves.TwoSigma, d.ExpectedMoves.ThreeSigma} {
			sub, err := CalculatePriceCurve(market, PriceCurveOptions{
				EvaluationTimestamp: evalTS,
				Volatility:          &vol,
				Model:               &PriceModel{Kind: kind},
				Spots:               []float64{iv.Lower, iv.Upper},
			})
			if err != nil {
				t.Fatalf("%s interval: %v", kind, err)
			}
			assertClose(t, sub.CoveredProbability, iv.Probability, 1e-10, string(kind)+".interval")
		}
	}
}

func TestImpliedRecoversBlackScholes(t *testing.T) {
	market := PriceMarketContext{Spot: 100, AsOfTimestamp: 0, RiskFreeRate: 0.04}
	evalTS := int64(365 * 86_400_000)

	for _, irregular := range []bool{true, false} {
		calls := make([]floe.NormalizedOption, 1841)
		for i := range calls {
			offset := 0.0
			if irregular && i%2 == 1 {
				offset = 0.04
			}
			calls[i] = makeCall(20+float64(i)/8+offset, evalTS)
		}
		d, err := CalculatePriceCurve(market, PriceCurveOptions{
			EvaluationTimestamp: evalTS,
			Model:               &PriceModel{Kind: ModelImplied, CallOptions: calls},
			Spots:               []float64{0, 100, 250},
		})
		if err != nil {
			t.Fatalf("implied irregular=%v: %v", irregular, err)
		}
		if d.Model != ModelImplied || d.Diagnostics == nil {
			t.Fatalf("expected implied diagnostics")
		}
		assertClose(t, d.Diagnostics.RawMass, 1, 1e-4, "rawMass")
		assertClose(t, d.Mean, 104.08108, 1e-2, "mean")
		assertClose(t, d.StandardDeviation, 21.026, 1e-1, "stdDev")
		assertClose(t, d.Points[1].CDF, 0.460172, 1e-4, "cdf@100")
		assertClose(t, d.Points[1].Density, 0.0198476, 1e-5, "density@100")
		assertClose(t, d.CoveredProbability, 1, 1e-12, "covered")

		for _, iv := range []PriceInterval{d.ExpectedMoves.OneSigma, d.ExpectedMoves.TwoSigma, d.ExpectedMoves.ThreeSigma} {
			sub, err := CalculatePriceCurve(market, PriceCurveOptions{
				EvaluationTimestamp: evalTS,
				Model:               &PriceModel{Kind: ModelImplied, CallOptions: calls},
				Spots:               []float64{iv.Lower, iv.Upper},
			})
			if err != nil {
				t.Fatalf("implied interval: %v", err)
			}
			assertClose(t, sub.CoveredProbability, iv.Probability, 1e-10, "implied.interval")
		}
	}
}

func TestTriangularClippedNoiseAndInvalidQuotes(t *testing.T) {
	market := PriceMarketContext{Spot: 100, AsOfTimestamp: 0, RiskFreeRate: 0.04}
	evalTS := int64(365 * 86_400_000)
	a := []floe.NormalizedOption{makeCall(90, evalTS), makeCall(100, evalTS), makeCall(110, evalTS)}

	d, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Model:               &PriceModel{Kind: ModelImplied, CallOptions: a},
		Spots:               []float64{90, 95, 100, 110},
	})
	if err != nil {
		t.Fatalf("triangular: %v", err)
	}
	assertClose(t, d.Points[1].CDF, 0.125, 1e-12, "tri.cdf")
	assertClose(t, d.StandardDeviation, math.Sqrt(100.0/6.0), 1e-12, "tri.stdDev")

	mids := []float64{12, 8, 1, 0.1}
	noisyCalls := make([]floe.NormalizedOption, 4)
	for i, s := range []float64{90, 100, 110, 120} {
		c := makeCall(s, evalTS)
		c.Bid, c.Ask = mids[i], mids[i]
		noisyCalls[i] = c
	}
	noisy, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Model:               &PriceModel{Kind: ModelImplied, CallOptions: noisyCalls},
	})
	if err != nil {
		t.Fatalf("noisy: %v", err)
	}
	if noisy.Diagnostics.ClippedStrikes != 1 {
		t.Fatalf("expected 1 clipped strike, got %d", noisy.Diagnostics.ClippedStrikes)
	}

	dup := append(append([]floe.NormalizedOption{}, a...), a[0])
	flat := make([]floe.NormalizedOption, len(a))
	copy(flat, a)
	for i := range flat {
		flat[i].Bid, flat[i].Ask = 1, 1
	}
	badExp := append([]floe.NormalizedOption{}, a...)
	badExp[0].ExpirationTimestamp = 2
	badBid := append([]floe.NormalizedOption{}, a...)
	badBid[0].Bid = -1
	badAsk := append([]floe.NormalizedOption{}, a...)
	badAsk[0].Ask = 0
	badType := append([]floe.NormalizedOption{}, a...)
	badType[0].OptionType = floe.Put

	for idx, inv := range [][]floe.NormalizedOption{a[1:], dup, flat, badExp, badBid, badAsk, badType} {
		if _, err := CalculatePriceCurve(market, PriceCurveOptions{
			EvaluationTimestamp: evalTS,
			Model:               &PriceModel{Kind: ModelImplied, CallOptions: inv},
		}); err == nil {
			t.Errorf("expected error for invalid case %d", idx)
		}
	}
}

func TestExactPnLCoordinatesAndRejections(t *testing.T) {
	market := PriceMarketContext{Spot: 100, AsOfTimestamp: 0, RiskFreeRate: 0.04}
	evalTS := int64(365 * 86_400_000)
	vol := 0.2

	pnlCurve, err := pnl.CalculatePnLCurve(
		pnl.PnLPosition{
			Legs: []pnl.PnLLeg{
				{
					Type:                pnl.LegTypeOption,
					OptionType:          floe.Call,
					Strike:              101,
					ExpirationTimestamp: evalTS,
					Quantity:            1,
					EntryPrice:          3,
					ImpliedVolatility:   pnl.Float64(0.2),
				},
			},
		},
		market,
		&pnl.PnLCurveOptions{
			PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(evalTS)},
			PriceRange:  &pnl.PnLPriceRange{Min: 50, Max: 150, Points: 10},
		},
	)
	if err != nil {
		t.Fatalf("pnl curve: %v", err)
	}
	spots := make([]float64, len(pnlCurve.Points))
	found101 := false
	for i, p := range pnlCurve.Points {
		spots[i] = p.Spot
		if p.Spot == 101 {
			found101 = true
		}
	}
	if !found101 {
		t.Fatalf("expected strike 101 in pnl coordinates")
	}

	pc, err := CalculatePriceCurve(market, PriceCurveOptions{
		EvaluationTimestamp: evalTS,
		Volatility:          &vol,
		Spots:               spots,
	})
	if err != nil {
		t.Fatalf("price curve on pnl spots: %v", err)
	}
	for i, p := range pc.Points {
		if p.Spot != spots[i] {
			t.Fatalf("spot mismatch at %d: %v != %v", i, p.Spot, spots[i])
		}
	}

	zero := 0.0
	neg := -1.0
	badCases := []PriceCurveOptions{
		{EvaluationTimestamp: evalTS, Volatility: &zero},
		{EvaluationTimestamp: evalTS, Volatility: &neg},
		{EvaluationTimestamp: 0, Volatility: &vol},
		{EvaluationTimestamp: -1, Volatility: &vol},
		{EvaluationTimestamp: evalTS, Volatility: &vol, Spots: []float64{2, 1}},
		{EvaluationTimestamp: evalTS, Volatility: &vol, Spots: []float64{1}, PriceRange: &PriceRange{Min: 0, Max: 1, Points: 2}},
	}
	for i, bad := range badCases {
		if _, err := CalculatePriceCurve(market, bad); err == nil {
			t.Errorf("expected error for degenerate case %d", i)
		}
	}
}
