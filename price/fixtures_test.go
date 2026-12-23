package price

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type priceFixturePayload struct {
	Version    int    `json:"version"`
	Generator  string `json:"generator"`
	Tolerances struct {
		Density  float64 `json:"density"`
		CDF      float64 `json:"cdf"`
		Moment   float64 `json:"moment"`
		Quantile float64 `json:"quantile"`
	} `json:"tolerances"`
	Cases []struct {
		Name     string             `json:"name"`
		Market   PriceMarketContext `json:"market"`
		Options  PriceCurveOptions  `json:"options"`
		Expected PriceCurveResult   `json:"expected"`
	} `json:"cases"`
}

func TestCrossLanguagePriceFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "price_fixtures.json"))
	if err != nil {
		t.Fatalf("read price fixtures: %v", err)
	}
	var fx priceFixturePayload
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal price fixtures: %v", err)
	}
	tol := fx.Tolerances

	for _, c := range fx.Cases {
		got, err := CalculatePriceCurve(c.Market, c.Options)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		if got.Model != c.Expected.Model {
			t.Errorf("%s.model: got %q, want %q", c.Name, got.Model, c.Expected.Model)
		}
		assertClose(t, got.Mean, c.Expected.Mean, tol.Moment, c.Name+".mean")
		assertClose(t, got.Median, c.Expected.Median, tol.Quantile, c.Name+".median")
		assertClose(t, got.StandardDeviation, c.Expected.StandardDeviation, tol.Moment, c.Name+".stdDev")
		assertClose(t, got.CoveredProbability, c.Expected.CoveredProbability, tol.CDF, c.Name+".covered")
		assertClose(t, got.ExpectedMoves.OneSigma.Lower, c.Expected.ExpectedMoves.OneSigma.Lower, tol.Quantile, c.Name+".1s.lower")
		assertClose(t, got.ExpectedMoves.OneSigma.Upper, c.Expected.ExpectedMoves.OneSigma.Upper, tol.Quantile, c.Name+".1s.upper")
		assertClose(t, got.ExpectedMoves.TwoSigma.Lower, c.Expected.ExpectedMoves.TwoSigma.Lower, tol.Quantile, c.Name+".2s.lower")
		assertClose(t, got.ExpectedMoves.TwoSigma.Upper, c.Expected.ExpectedMoves.TwoSigma.Upper, tol.Quantile, c.Name+".2s.upper")
		assertClose(t, got.ExpectedMoves.ThreeSigma.Lower, c.Expected.ExpectedMoves.ThreeSigma.Lower, tol.Quantile, c.Name+".3s.lower")
		assertClose(t, got.ExpectedMoves.ThreeSigma.Upper, c.Expected.ExpectedMoves.ThreeSigma.Upper, tol.Quantile, c.Name+".3s.upper")

		if c.Expected.Diagnostics != nil {
			if got.Diagnostics == nil {
				t.Fatalf("%s: missing diagnostics", c.Name)
			}
			assertClose(t, got.Diagnostics.RawMass, c.Expected.Diagnostics.RawMass, tol.CDF, c.Name+".rawMass")
			if got.Diagnostics.ClippedStrikes != c.Expected.Diagnostics.ClippedStrikes {
				t.Errorf("%s.clippedStrikes: got %d, want %d", c.Name, got.Diagnostics.ClippedStrikes, c.Expected.Diagnostics.ClippedStrikes)
			}
		}

		if len(got.Points) != len(c.Expected.Points) {
			t.Fatalf("%s.points len: got %d, want %d", c.Name, len(got.Points), len(c.Expected.Points))
		}
		for i, wantPt := range c.Expected.Points {
			gotPt := got.Points[i]
			assertClose(t, gotPt.Spot, wantPt.Spot, tol.Quantile, c.Name+".pt.spot")
			assertClose(t, gotPt.Density, wantPt.Density, tol.Density, c.Name+".pt.density")
			assertClose(t, gotPt.CDF, wantPt.CDF, tol.CDF, c.Name+".pt.cdf")
		}
	}
}
