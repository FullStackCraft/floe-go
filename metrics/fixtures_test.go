package metrics

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/FullStackCraft/floe-go/pnl"
)

type metricsFixturePayload struct {
	Version    int    `json:"version"`
	Generator  string `json:"generator"`
	Tolerances struct {
		Probability float64 `json:"probability"`
		Ratio       float64 `json:"ratio"`
		Money       float64 `json:"money"`
		PnLBound    float64 `json:"pnlBound"`
		BreakEven   float64 `json:"breakEven"`
		Greeks      float64 `json:"greeks"`
		Margin      float64 `json:"margin"`
	} `json:"tolerances"`
	Market              pnl.PnLMarketContext `json:"market"`
	ProbabilityFixtures []struct {
		Name     string              `json:"name"`
		Kind     string              `json:"kind"`
		Target   float64             `json:"target"`
		Lower    float64             `json:"lower"`
		Upper    float64             `json:"upper"`
		UpperInf bool                `json:"upperInf"`
		Params   LognormalPriceParams `json:"params"`
		Expected float64             `json:"expected"`
	} `json:"probabilityFixtures"`
	RewardToRiskFixtures []struct {
		MaxProfit float64 `json:"maxProfit"`
		MaxLoss   float64 `json:"maxLoss"`
		Expected  float64 `json:"expected"`
	} `json:"rewardToRiskFixtures"`
	KellyFixtures []struct {
		ProbabilityOfWin float64 `json:"probabilityOfWin"`
		WinLossRatio     float64 `json:"winLossRatio"`
		WinLossRatioInf  bool    `json:"winLossRatioInf"`
		Expected         float64 `json:"expected"`
	} `json:"kellyFixtures"`
	AnnualizedReturnFixtures []struct {
		TotalReturn float64         `json:"totalReturn"`
		Days        float64         `json:"days"`
		Compounding CompoundingMode `json:"compounding"`
		Expected    float64         `json:"expected"`
	} `json:"annualizedReturnFixtures"`
	PositionMetricsFixtures []struct {
		ID              string                 `json:"id"`
		Name            string                 `json:"name"`
		Position        pnl.PnLPosition        `json:"position"`
		Baseline        PositionMetrics        `json:"baseline"`
		ScenarioOptions PositionMetricsOptions `json:"scenarioOptions"`
		Scenario        PositionMetrics        `json:"scenario"`
	} `json:"positionMetricsFixtures"`
	MarginFixtures []struct {
		ID       string            `json:"id"`
		Name     string            `json:"name"`
		Position pnl.PnLPosition   `json:"position"`
		Margin   MarginRequirement `json:"margin"`
		Cash     MarginRequirement `json:"cash"`
	} `json:"marginFixtures"`
	SpecialMarginCases []struct {
		Name     string            `json:"name"`
		Position pnl.PnLPosition   `json:"position"`
		Options  MarginOptions     `json:"options"`
		Expected MarginRequirement `json:"expected"`
	} `json:"specialMarginCases"`
}

func assertFixtureClose(t *testing.T, got, want, tol float64, label string) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s: got %.10g, want %.10g (diff %.3g > tol %.3g)", label, got, want, math.Abs(got-want), tol)
	}
}

func assertOptClose(t *testing.T, got, want *float64, tol float64, label string) {
	t.Helper()
	if (got == nil) != (want == nil) {
		t.Errorf("%s: nil mismatch got=%v want=%v", label, got, want)
		return
	}
	if got != nil && want != nil {
		assertFixtureClose(t, *got, *want, tol, label)
	}
}

func assertMarginEqual(t *testing.T, got, want MarginRequirement, tol float64, label string) {
	t.Helper()
	if got.Permitted != want.Permitted {
		t.Errorf("%s.permitted: got %v, want %v (got.reason=%q want.reason=%q)", label, got.Permitted, want.Permitted, got.Reason, want.Reason)
		return
	}
	assertOptClose(t, got.InitialRequirement, want.InitialRequirement, tol, label+".initialRequirement")
	assertFixtureClose(t, got.ShortProceeds, want.ShortProceeds, tol, label+".shortProceeds")
	assertFixtureClose(t, got.ProceedsApplied, want.ProceedsApplied, tol, label+".proceedsApplied")
	assertOptClose(t, got.NetRequirement, want.NetRequirement, tol, label+".netRequirement")
	if len(got.Components) != len(want.Components) {
		t.Errorf("%s.components len: got %d, want %d (%+v vs %+v)", label, len(got.Components), len(want.Components), got.Components, want.Components)
		return
	}
	for i := range got.Components {
		gc, wc := got.Components[i], want.Components[i]
		if gc.Rule != wc.Rule {
			t.Errorf("%s.components[%d].rule: got %q, want %q", label, i, gc.Rule, wc.Rule)
		}
		assertFixtureClose(t, gc.Amount, wc.Amount, tol, label+".component.amount")
	}
}

func assertMetricsEqual(t *testing.T, got, want PositionMetrics, fx *metricsFixturePayload, label string) {
	t.Helper()
	tol := fx.Tolerances
	assertFixtureClose(t, got.TotalEntryCost, want.TotalEntryCost, tol.Money, label+".totalEntryCost")
	if (got.HorizonTimestamp == nil) != (want.HorizonTimestamp == nil) {
		t.Errorf("%s.horizonTimestamp nil mismatch", label)
	} else if got.HorizonTimestamp != nil && *got.HorizonTimestamp != *want.HorizonTimestamp {
		t.Errorf("%s.horizonTimestamp: got %d, want %d", label, *got.HorizonTimestamp, *want.HorizonTimestamp)
	}
	assertOptClose(t, got.DaysToExpiration, want.DaysToExpiration, 1e-6, label+".daysToExpiration")
	if got.Method != want.Method {
		t.Errorf("%s.method: got %q, want %q", label, got.Method, want.Method)
	}
	if got.MaxProfit.Kind != want.MaxProfit.Kind {
		t.Errorf("%s.maxProfit.kind: got %q, want %q", label, got.MaxProfit.Kind, want.MaxProfit.Kind)
	} else if got.MaxProfit.Kind == pnl.BoundFinite {
		assertFixtureClose(t, got.MaxProfit.Amount, want.MaxProfit.Amount, tol.PnLBound, label+".maxProfit")
	}
	if got.MaxLoss.Kind != want.MaxLoss.Kind {
		t.Errorf("%s.maxLoss.kind: got %q, want %q", label, got.MaxLoss.Kind, want.MaxLoss.Kind)
	} else if got.MaxLoss.Kind == pnl.BoundFinite {
		assertFixtureClose(t, got.MaxLoss.Amount, want.MaxLoss.Amount, tol.PnLBound, label+".maxLoss")
	}
	if len(got.BreakEvens) != len(want.BreakEvens) {
		t.Errorf("%s.breakEvens len: got %d (%v), want %d (%v)", label, len(got.BreakEvens), got.BreakEvens, len(want.BreakEvens), want.BreakEvens)
	} else {
		for i := range got.BreakEvens {
			assertFixtureClose(t, got.BreakEvens[i], want.BreakEvens[i], tol.BreakEven, label+".breakEven")
		}
	}
	assertOptClose(t, got.Volatility, want.Volatility, tol.Probability, label+".volatility")
	assertFixtureClose(t, got.Drift, want.Drift, tol.Probability, label+".drift")
	assertOptClose(t, got.ProbabilityOfProfit, want.ProbabilityOfProfit, tol.Probability, label+".pop")
	assertOptClose(t, got.ExpectedValue, want.ExpectedValue, tol.Money, label+".ev")
	assertOptClose(t, got.AverageProfit, want.AverageProfit, tol.Money, label+".avgProfit")
	assertOptClose(t, got.AverageLoss, want.AverageLoss, tol.Money, label+".avgLoss")
	assertOptClose(t, got.RewardToRiskRatio, want.RewardToRiskRatio, tol.Ratio, label+".rr")
	assertOptClose(t, got.KellyFraction, want.KellyFraction, tol.Ratio, label+".kelly")
	assertFixtureClose(t, got.Greeks.Delta, want.Greeks.Delta, tol.Greeks, label+".delta")
	assertFixtureClose(t, got.Greeks.Gamma, want.Greeks.Gamma, tol.Greeks, label+".gamma")
	assertFixtureClose(t, got.Greeks.Theta, want.Greeks.Theta, tol.Greeks, label+".theta")
	assertFixtureClose(t, got.Greeks.Vega, want.Greeks.Vega, tol.Greeks, label+".vega")
	assertFixtureClose(t, got.Greeks.Rho, want.Greeks.Rho, tol.Greeks, label+".rho")
}

func TestCrossLanguageMetricsFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "metrics_fixtures.json"))
	if err != nil {
		t.Fatalf("read metrics fixtures: %v", err)
	}
	var fx metricsFixturePayload
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal metrics fixtures: %v", err)
	}

	for _, c := range fx.ProbabilityFixtures {
		var got float64
		var err error
		switch c.Kind {
		case "above":
			got, err = ProbabilityOfFinishingAbove(c.Target, c.Params)
		case "below":
			got, err = ProbabilityOfFinishingBelow(c.Target, c.Params)
		case "between":
			upper := c.Upper
			if c.UpperInf {
				upper = math.Inf(1)
			}
			got, err = ProbabilityOfFinishingBetween(c.Lower, upper, c.Params)
		}
		if err != nil {
			t.Fatalf("prob %s: %v", c.Name, err)
		}
		assertFixtureClose(t, got, c.Expected, fx.Tolerances.Probability, "prob."+c.Name)
	}

	for i, c := range fx.RewardToRiskFixtures {
		got, err := RewardToRiskRatio(c.MaxProfit, c.MaxLoss)
		if err != nil {
			t.Fatalf("rr[%d]: %v", i, err)
		}
		assertFixtureClose(t, got, c.Expected, fx.Tolerances.Ratio, "rr")
	}

	for i, c := range fx.KellyFixtures {
		b := c.WinLossRatio
		if c.WinLossRatioInf {
			b = math.Inf(1)
		}
		got, err := KellyFraction(c.ProbabilityOfWin, b)
		if err != nil {
			t.Fatalf("kelly[%d]: %v", i, err)
		}
		assertFixtureClose(t, got, c.Expected, fx.Tolerances.Ratio, "kelly")
	}

	for i, c := range fx.AnnualizedReturnFixtures {
		got, err := AnnualizedReturn(c.TotalReturn, c.Days, &AnnualizedReturnOptions{Compounding: c.Compounding})
		if err != nil {
			t.Fatalf("annualized[%d]: %v", i, err)
		}
		assertFixtureClose(t, got, c.Expected, fx.Tolerances.Ratio, "annualized")
	}

	for _, sf := range fx.PositionMetricsFixtures {
		baseGot, err := CalculatePositionMetrics(sf.Position, fx.Market, nil)
		if err != nil {
			t.Fatalf("metrics %s baseline: %v", sf.ID, err)
		}
		assertMetricsEqual(t, *baseGot, sf.Baseline, &fx, sf.ID+".baseline")

		scenGot, err := CalculatePositionMetrics(sf.Position, fx.Market, &sf.ScenarioOptions)
		if err != nil {
			t.Fatalf("metrics %s scenario: %v", sf.ID, err)
		}
		assertMetricsEqual(t, *scenGot, sf.Scenario, &fx, sf.ID+".scenario")
	}

	for _, mf := range fx.MarginFixtures {
		gotMargin, err := CalculateMarginRequirement(mf.Position, fx.Market, &MarginOptions{Account: AccountMargin})
		if err != nil {
			t.Fatalf("margin %s: %v", mf.ID, err)
		}
		assertMarginEqual(t, *gotMargin, mf.Margin, fx.Tolerances.Margin, mf.ID+".margin")

		gotCash, err := CalculateMarginRequirement(mf.Position, fx.Market, &MarginOptions{Account: AccountCash})
		if err != nil {
			t.Fatalf("cash %s: %v", mf.ID, err)
		}
		assertMarginEqual(t, *gotCash, mf.Cash, fx.Tolerances.Margin, mf.ID+".cash")
	}

	for _, sc := range fx.SpecialMarginCases {
		got, err := CalculateMarginRequirement(sc.Position, fx.Market, &sc.Options)
		if err != nil {
			t.Fatalf("special margin %s: %v", sc.Name, err)
		}
		assertMarginEqual(t, *got, sc.Expected, fx.Tolerances.Margin, "special."+sc.Name)
	}
}
