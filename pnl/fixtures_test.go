package pnl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type fixturePayload struct {
	Version    int    `json:"version"`
	Generator  string `json:"generator"`
	Tolerances struct {
		PnL           float64 `json:"pnl"`
		Price         float64 `json:"price"`
		BreakEven     float64 `json:"breakEven"`
		Greeks        float64 `json:"greeks"`
		Sensitivities float64 `json:"sensitivities"`
	} `json:"tolerances"`
	Market           PnLMarketContext `json:"market"`
	StrategyFixtures []struct {
		Name               string      `json:"name"`
		Position           PnLPosition `json:"position"`
		EarliestExpiration int64       `json:"earliestExpiration"`
		TotalEntryCost     float64     `json:"totalEntryCost"`
		HorizonCurve       struct {
			Options              PnLCurveOptions          `json:"options"`
			PnLAtCurrentSpot     float64                  `json:"pnlAtCurrentSpot"`
			Points               []PnLPoint               `json:"points"`
			BreakEvens           *PnLBreakEvens           `json:"breakEvens"`
			ExpirationStatistics *PnLExpirationStatistics `json:"expirationStatistics"`
			SampledStatistics    *PnLSampledStatistics    `json:"sampledStatistics"`
		} `json:"horizonCurve"`
		TheoreticalCurve struct {
			Options           PnLCurveOptions       `json:"options"`
			PnLAtCurrentSpot  float64               `json:"pnlAtCurrentSpot"`
			Points            []PnLPoint            `json:"points"`
			BreakEvens        *PnLBreakEvens        `json:"breakEvens"`
			SampledStatistics *PnLSampledStatistics `json:"sampledStatistics"`
		} `json:"theoreticalCurve"`
	} `json:"strategyFixtures"`
	PointScenarioFixtures []struct {
		Position PnLPosition     `json:"position"`
		Scenario PnLPointOptions `json:"scenario"`
		Expected PnLPoint        `json:"expected"`
	} `json:"pointScenarioFixtures"`
	SurfaceFixtures []struct {
		Name     string            `json:"name"`
		Position PnLPosition       `json:"position"`
		Options  PnLSurfaceOptions `json:"options"`
		Expected struct {
			Width     int       `json:"width"`
			Height    int       `json:"height"`
			PnL       []float64 `json:"pnl"`
			MinPnL    float64   `json:"minPnL"`
			MaxPnL    float64   `json:"maxPnL"`
			FixedSpot float64   `json:"fixedSpot"`
		} `json:"expected"`
	} `json:"surfaceFixtures"`
}

func TestCrossLanguageJSONFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "pnl_fixtures.json"))
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	var fx fixturePayload
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal fixtures: %v", err)
	}

	tol := fx.Tolerances

	for _, sf := range fx.StrategyFixtures {
		id := sf.Position.ID
		prep, err := PreparePnLPosition(sf.Position, fx.Market)
		if err != nil {
			t.Fatalf("%s prepare: %v", id, err)
		}
		if prep.EarliestExpiration == nil || *prep.EarliestExpiration != sf.EarliestExpiration {
			t.Fatalf("%s earliestExpiration mismatch", id)
		}
		assertClose(t, prep.TotalEntryCost, sf.TotalEntryCost, tol.PnL, id+".totalEntryCost")

		// Horizon curve
		hc, err := prep.CalculateCurve(&sf.HorizonCurve.Options)
		if err != nil {
			t.Fatalf("%s horizon curve: %v", id, err)
		}
		assertClose(t, hc.PnLAtCurrentSpot, sf.HorizonCurve.PnLAtCurrentSpot, tol.PnL, id+".horizon.pnlAtCurrentSpot")
		if len(hc.Points) != len(sf.HorizonCurve.Points) {
			t.Fatalf("%s horizon point count %d != %d", id, len(hc.Points), len(sf.HorizonCurve.Points))
		}
		for i, want := range sf.HorizonCurve.Points {
			assertClose(t, hc.Points[i].Spot, want.Spot, tol.BreakEven, id+".horizon.spot")
			assertClose(t, hc.Points[i].PositionValue, want.PositionValue, tol.PnL, id+".horizon.posVal")
			assertClose(t, hc.Points[i].PnL, want.PnL, tol.PnL, id+".horizon.pnl")
		}
		if len(hc.BreakEvens.Prices) != len(sf.HorizonCurve.BreakEvens.Prices) {
			t.Fatalf("%s horizon breakEven count mismatch", id)
		}
		for i, want := range sf.HorizonCurve.BreakEvens.Prices {
			assertClose(t, hc.BreakEvens.Prices[i], want, tol.BreakEven, id+".horizon.be")
		}
		if hc.ExpirationStatistics.MaxProfit.Kind != sf.HorizonCurve.ExpirationStatistics.MaxProfit.Kind {
			t.Fatalf("%s maxProfit kind mismatch", id)
		}
		if hc.ExpirationStatistics.MaxProfit.Kind == BoundFinite {
			assertClose(t, hc.ExpirationStatistics.MaxProfit.Amount, sf.HorizonCurve.ExpirationStatistics.MaxProfit.Amount, tol.PnL, id+".maxProfit")
		}
		if hc.ExpirationStatistics.MaxLoss.Kind == BoundFinite {
			assertClose(t, hc.ExpirationStatistics.MaxLoss.Amount, sf.HorizonCurve.ExpirationStatistics.MaxLoss.Amount, tol.PnL, id+".maxLoss")
		}
		assertRegionsEqual(t, hc.ExpirationStatistics.MaxProfitRegions, sf.HorizonCurve.ExpirationStatistics.MaxProfitRegions, id+".profitRegions")
		assertRegionsEqual(t, hc.ExpirationStatistics.MaxLossRegions, sf.HorizonCurve.ExpirationStatistics.MaxLossRegions, id+".lossRegions")

		// Theoretical curve
		tc, err := prep.CalculateCurve(&sf.TheoreticalCurve.Options)
		if err != nil {
			t.Fatalf("%s theoretical curve: %v", id, err)
		}
		assertClose(t, tc.PnLAtCurrentSpot, sf.TheoreticalCurve.PnLAtCurrentSpot, tol.PnL, id+".theo.pnlAtCurrentSpot")
		if len(tc.Points) != len(sf.TheoreticalCurve.Points) {
			t.Fatalf("%s theoretical point count %d != %d", id, len(tc.Points), len(sf.TheoreticalCurve.Points))
		}
		for i, want := range sf.TheoreticalCurve.Points {
			assertClose(t, tc.Points[i].Spot, want.Spot, tol.BreakEven, id+".theo.spot")
			assertClose(t, tc.Points[i].PnL, want.PnL, tol.PnL, id+".theo.pnl")
		}
		for i, want := range sf.TheoreticalCurve.BreakEvens.Prices {
			assertClose(t, tc.BreakEvens.Prices[i], want, tol.BreakEven, id+".theo.be")
		}
	}

	for i, pf := range fx.PointScenarioFixtures {
		label := string(pf.Scenario.VolatilityModel.Kind)
		res, err := CalculatePnL(pf.Position, fx.Market, &pf.Scenario)
		if err != nil {
			t.Fatalf("point[%d] %s: %v", i, label, err)
		}
		assertClose(t, res.PnL, pf.Expected.PnL, tol.PnL, label+".pnl")
		assertClose(t, res.PositionValue, pf.Expected.PositionValue, tol.PnL, label+".positionValue")
		assertClose(t, *res.ExpirationPnL, *pf.Expected.ExpirationPnL, tol.PnL, label+".expirationPnL")
		for j, wantLeg := range pf.Expected.Legs {
			gotLeg := res.Legs[j]
			assertClose(t, gotLeg.TheoreticalPrice, wantLeg.TheoreticalPrice, tol.Price, label+".legPrice")
			assertClose(t, *gotLeg.ImpliedVolatility, *wantLeg.ImpliedVolatility, tol.Price, label+".legIV")
		}
		assertClose(t, res.Greeks.Delta, pf.Expected.Greeks.Delta, tol.Greeks, label+".delta")
		assertClose(t, res.Greeks.Gamma, pf.Expected.Greeks.Gamma, tol.Greeks, label+".gamma")
		assertClose(t, res.Greeks.Theta, pf.Expected.Greeks.Theta, tol.Greeks, label+".theta")
		assertClose(t, res.Greeks.Vega, pf.Expected.Greeks.Vega, tol.Greeks, label+".vega")
		assertClose(t, res.Greeks.Rho, pf.Expected.Greeks.Rho, tol.Greeks, label+".rho")
		assertClose(t, res.ScenarioSensitivities.Delta, pf.Expected.ScenarioSensitivities.Delta, tol.Sensitivities, label+".sensDelta")
		assertClose(t, res.ScenarioSensitivities.Gamma, pf.Expected.ScenarioSensitivities.Gamma, tol.Sensitivities, label+".sensGamma")
	}

	for _, surfFx := range fx.SurfaceFixtures {
		res, err := CalculatePnLSurface(surfFx.Position, fx.Market, surfFx.Options)
		if err != nil {
			t.Fatalf("surface %s: %v", surfFx.Name, err)
		}
		if res.Width != surfFx.Expected.Width || res.Height != surfFx.Expected.Height {
			t.Fatalf("surface %s dims mismatch", surfFx.Name)
		}
		assertClose(t, res.MinPnL, surfFx.Expected.MinPnL, tol.PnL, surfFx.Name+".minPnL")
		assertClose(t, res.MaxPnL, surfFx.Expected.MaxPnL, tol.PnL, surfFx.Name+".maxPnL")
		for j, want := range surfFx.Expected.PnL {
			assertClose(t, res.PnL[j], want, tol.PnL, surfFx.Name+".cell")
		}
	}
}
