package metrics

import (
	"math"
	"strings"
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
	"github.com/FullStackCraft/floe-go/pnl"
)

func assertClose(t *testing.T, got, want, tol float64, label string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.15g, want %.15g (tol %g)", label, got, want, tol)
	}
}

func TestReturnsAndKellyPrimitives(t *testing.T) {
	ratio, err := RewardToRiskRatio(200, 1000)
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, ratio, 0.2, 1e-15, "rr")
	kf, err := KellyFraction(0.7, ratio)
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, kf, -0.8, 1e-12, "kelly")
	ann, err := AnnualizedReturn(ratio, 30, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, ann, 2.4333333333333, 1e-10, "ann simple")

	spread, _ := RewardToRiskRatio(250, 1750)
	kf2, _ := KellyFraction(0.6, spread)
	assertClose(t, kf2, -2.2, 1e-12, "kelly spread")
	ann2, _ := AnnualizedReturn(spread, 45, nil)
	assertClose(t, ann2, 1.15873015873, 1e-10, "ann spread")

	even, _ := KellyFraction(0.55, 1)
	assertClose(t, even, 0.1, 1e-12, "kelly even")
	infK, _ := KellyFraction(0.4, math.Inf(1))
	if infK != 0.4 {
		t.Fatalf("expected 0.4 for Inf payoff ratio, got %v", infK)
	}

	comp, _ := AnnualizedReturn(0.01, 7, &AnnualizedReturnOptions{Compounding: CompoundingCompound})
	assertClose(t, comp, math.Pow(1.01, 365.0/7.0)-1, 1e-12, "ann compound")
	minusOne, _ := AnnualizedReturn(-1, 30, &AnnualizedReturnOptions{Compounding: CompoundingCompound})
	if minusOne != -1 {
		t.Fatalf("expected -1, got %v", minusOne)
	}
	d252, _ := AnnualizedReturn(0.1, 252, &AnnualizedReturnOptions{DaysPerYear: pnl.Float64(252)})
	assertClose(t, d252, 0.1, 1e-15, "ann 252")

	// Reject invalid inputs
	if _, err := RewardToRiskRatio(100, 0); err == nil {
		t.Fatal("expected error on 0 loss")
	}
	if _, err := RewardToRiskRatio(math.NaN(), 1); err == nil {
		t.Fatal("expected error on NaN profit")
	}
	if _, err := KellyFraction(1.1, 1); err == nil {
		t.Fatal("expected error on prob > 1")
	}
	if _, err := KellyFraction(0.5, 0); err == nil {
		t.Fatal("expected error on 0 payoff ratio")
	}
	if _, err := AnnualizedReturn(0.1, 0, nil); err == nil {
		t.Fatal("expected error on 0 days")
	}
	if _, err := AnnualizedReturn(-1.5, 30, &AnnualizedReturnOptions{Compounding: CompoundingCompound}); err == nil {
		t.Fatal("expected error on compound < -1")
	}
	if _, err := AnnualizedReturn(5, 1e-300, &AnnualizedReturnOptions{Compounding: CompoundingCompound}); err == nil {
		t.Fatal("expected overflow error")
	}
	if _, err := AnnualizedReturn(0.1, 30, &AnnualizedReturnOptions{Compounding: "monthly"}); err == nil {
		t.Fatal("expected invalid compounding error")
	}
}

func TestLognormalProbabilities(t *testing.T) {
	base := LognormalPriceParams{Spot: 100, Volatility: 0.2, TimeToExpiry: 1, RiskFreeRate: 0.05}
	p1, err := ProbabilityOfFinishingAbove(100, base)
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, p1, 0.5596176923702425, 1e-13, "above 100")

	withDrift := base
	withDrift.Drift = pnl.Float64(0.1)
	p2, _ := ProbabilityOfFinishingAbove(100, withDrift)
	assertClose(t, p2, 0.6554217416103241, 1e-13, "above 100 drift 0.1")

	withYield := base
	withYield.DividendYield = 0.02
	pBand, _ := ProbabilityOfFinishingBetween(90, 110, withYield)
	assertClose(t, pBand, 0.3831103524010947, 1e-13, "between 90-110")
	pBelow, _ := ProbabilityOfFinishingBelow(95, withYield)
	assertClose(t, pBelow, 0.3796247519959931, 1e-13, "below 95")
	pAbove95, _ := ProbabilityOfFinishingAbove(95, withYield)
	assertClose(t, pAbove95+pBelow, 1, 1e-14, "complement")
	pAll, _ := ProbabilityOfFinishingBetween(0, math.Inf(1), withYield)
	assertClose(t, pAll, 1, 1e-14, "0 to Inf")

	// Tail precision & degenerate distributions
	tail, _ := ProbabilityOfFinishingAbove(1000, base)
	if !(tail > 0 && tail < 1e-25) {
		t.Fatalf("unexpected tail %v", tail)
	}
	bandTail, _ := ProbabilityOfFinishingBetween(1000, 1001, base)
	if !(bandTail > 0) {
		t.Fatalf("expected positive narrow far-tail probability")
	}

	expired := base
	expired.TimeToExpiry = 0
	if v, _ := ProbabilityOfFinishingAbove(99, expired); v != 1 {
		t.Fatalf("expected 1, got %v", v)
	}
	if v, _ := ProbabilityOfFinishingAbove(100, expired); v != 0 {
		t.Fatalf("expected 0, got %v", v)
	}
	zeroVol := base
	zeroVol.Volatility = 0
	if v, _ := ProbabilityOfFinishingAbove(105, zeroVol); v != 1 {
		t.Fatalf("expected 1 at zero vol")
	}
	if v, _ := ProbabilityOfFinishingAbove(106, zeroVol); v != 0 {
		t.Fatalf("expected 0 at zero vol")
	}

	if _, err := ProbabilityOfFinishingAbove(-1, base); err == nil {
		t.Fatal("expected error for negative price")
	}
	if _, err := ProbabilityOfFinishingBetween(110, 90, base); err == nil {
		t.Fatal("expected error for lower > upper")
	}
}

func TestPositionMetricsAnalyticAndNumerical(t *testing.T) {
	const yearMs int64 = 31536000000
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	market := pnl.PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0.05, DividendYield: 0.01}

	makeLeg := func(optType floe.OptionType, qty, strike, iv, years float64, ctx pnl.PnLMarketContext) pnl.PnLLeg {
		price := blackscholes.BlackScholes(floe.BlackScholesParams{
			Spot: ctx.Spot, Strike: strike, TimeToExpiry: years, Volatility: iv,
			RiskFreeRate: ctx.RiskFreeRate, DividendYield: ctx.DividendYield, OptionType: optType,
		})
		return pnl.PnLLeg{
			Type:                pnl.LegTypeOption,
			OptionType:          optType,
			Quantity:            qty,
			Strike:              strike,
			ImpliedVolatility:   pnl.Float64(iv),
			ExpirationTimestamp: now + int64(math.Round(years*float64(yearMs))),
			EntryPrice:          price,
		}
	}

	call := makeLeg(floe.Call, 1, 100, 0.2, 1, market)
	be := 100 + call.EntryPrice
	m, err := CalculatePositionMetrics(pnl.PnLPosition{Legs: []pnl.PnLLeg{call}}, market, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != pnl.MethodAnalytic || m.RewardToRiskRatio != nil {
		t.Fatalf("unexpected method/rr: %+v", m)
	}
	assertClose(t, m.BreakEvens[0], be, 1e-10, "be")
	pAbove, _ := ProbabilityOfFinishingAbove(be, LognormalPriceParams{
		Spot: 100, Volatility: 0.2, TimeToExpiry: 1, RiskFreeRate: 0.05, DividendYield: 0.01,
	})
	assertClose(t, *m.ProbabilityOfProfit, pAbove, 1e-12, "pop")
	assertClose(t, *m.ExpectedValue, 100*(math.Exp(0.05)-1)*call.EntryPrice, 1e-8, "risk-neutral EV")

	p := *m.ProbabilityOfProfit
	assertClose(t, p*(*m.AverageProfit)-(1-p)*(*m.AverageLoss), *m.ExpectedValue, 1e-8, "ev decomposition")
	wantKelly, _ := KellyFraction(p, (*m.AverageProfit)/(*m.AverageLoss))
	assertClose(t, *m.KellyFraction, wantKelly, 1e-12, "kelly")

	// Stock-only position has nil horizon
	stockMetrics, err := CalculatePositionMetrics(
		pnl.PnLPosition{Legs: []pnl.PnLLeg{{Type: pnl.LegTypeStock, Quantity: 100, EntryPrice: 100}}},
		market,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if stockMetrics.HorizonTimestamp != nil || stockMetrics.ProbabilityOfProfit != nil || stockMetrics.Greeks.Delta != 100 {
		t.Fatalf("unexpected stock metrics: %+v", stockMetrics)
	}

	// Numerical calendar forward martingale check
	flat := pnl.PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0.05, DividendYield: 0}
	years := 30.0 / 365.0
	near := makeLeg(floe.Call, -1, 100, 0.25, years, flat)
	far := makeLeg(floe.Call, 1, 100, 0.25, 90.0/365.0, flat)
	debit := 100 * (far.EntryPrice - near.EntryPrice)
	calM, err := CalculatePositionMetrics(pnl.PnLPosition{Legs: []pnl.PnLLeg{near, far}}, flat, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calM.Method != pnl.MethodNumerical || len(calM.BreakEvens) != 2 {
		t.Fatalf("unexpected calendar metrics: %+v", calM)
	}
	assertClose(t, *calM.ExpectedValue, (math.Exp(0.05*years)-1)*debit, 1e-3, "calendar EV")
	assertClose(t, calM.MaxLoss.Amount, debit, 1e-8, "calendar maxLoss")
}

func TestCboeAndRegTMarginRequirements(t *testing.T) {
	asOf := time.Date(2021, 1, 4, 0, 0, 0, 0, time.UTC).UnixMilli()
	months := func(n int) int64 {
		return time.UnixMilli(asOf).UTC().AddDate(0, n, 0).UnixMilli()
	}
	opt := func(optType floe.OptionType, qty, strike, entry float64, expMonths int) pnl.PnLLeg {
		return pnl.PnLLeg{
			Type:                pnl.LegTypeOption,
			OptionType:          optType,
			Quantity:            qty,
			Strike:              strike,
			EntryPrice:          entry,
			ExpirationTimestamp: months(expMonths),
		}
	}
	stock := func(qty, entry float64) pnl.PnLLeg {
		return pnl.PnLLeg{Type: pnl.LegTypeStock, Quantity: qty, EntryPrice: entry}
	}
	expectMargin := func(spot float64, legs []pnl.PnLLeg, opts *MarginOptions, initWant, netWant float64, label string) *MarginRequirement {
		t.Helper()
		res, err := CalculateMarginRequirement(
			pnl.PnLPosition{Legs: legs},
			pnl.PnLMarketContext{Spot: spot, AsOfTimestamp: asOf, RiskFreeRate: 0},
			opts,
		)
		if err != nil {
			t.Fatalf("%s err: %v", label, err)
		}
		if !res.Permitted {
			t.Fatalf("%s expected permitted, got %s", label, res.Reason)
		}
		assertClose(t, *res.InitialRequirement, initWant, 1e-6, label+".initial")
		assertClose(t, *res.NetRequirement, netWant, 1e-6, label+".net")
		return res
	}

	// Long options & >9m LEAPS
	expectMargin(128.5, []pnl.PnLLeg{opt(floe.Call, 1, 125, 5, 6)}, nil, 500, 500, "long call")
	leaps := expectMargin(78, []pnl.PnLLeg{opt(floe.Call, 1, 80, 12, 18)}, nil, 900, 900, "leaps margin")
	if leaps.Components[0].Rule != RuleLongOptionMarginable {
		t.Fatalf("expected longOptionMarginable, got %v", leaps.Components[0].Rule)
	}
	expectMargin(78, []pnl.PnLLeg{opt(floe.Call, 1, 80, 12, 18)}, &MarginOptions{Account: AccountCash}, 1200, 1200, "leaps cash")
	expectMargin(78, []pnl.PnLLeg{opt(floe.Call, 1, 80, 12, 9)}, nil, 1200, 1200, "exact 9m")

	// Uncovered shorts, broad-based index, leveraged ETF
	expectMargin(95, []pnl.PnLLeg{opt(floe.Put, -1, 80, 2, 2)}, nil, 1000, 800, "short put")
	expectMargin(128.5, []pnl.PnLLeg{opt(floe.Call, -1, 120, 8.4, 2)}, nil, 3410, 2570, "short call")
	expectMargin(433.35, []pnl.PnLLeg{opt(floe.Put, -1, 430, 7.8, 2)}, &MarginOptions{BroadBasedIndex: true}, 6945.25, 6165.25, "broad index")
	expectMargin(970, []pnl.PnLLeg{opt(floe.Put, -1, 725, 3, 2)}, &MarginOptions{LeverageFactor: pnl.Float64(2)}, 14800, 14500, "2x lev")

	// Straddle, spreads, boxes, butterflies, iron condor
	expectMargin(92.63, []pnl.PnLLeg{opt(floe.Call, -1, 90, 7, 2), opt(floe.Put, -1, 90, 3.7, 2)}, nil, 2922.6, 1852.6, "straddle")
	expectMargin(128.5, []pnl.PnLLeg{opt(floe.Call, 1, 125, 3.8, 2), opt(floe.Call, -1, 120, 8.4, 2)}, nil, 880, 40, "credit call spread")
	expectMargin(50, []pnl.PnLLeg{opt(floe.Call, 1, 40, 15.4, 2), opt(floe.Call, -1, 50, 7.2, 2), opt(floe.Put, 1, 50, 1.75, 2), opt(floe.Put, -1, 40, 0.4, 2)}, nil, 1715, 955, "long box")
	expectMargin(92.38, []pnl.PnLLeg{stock(100, 92.38), opt(floe.Call, -1, 90, 7, 2)}, nil, 4619, 3919, "covered call")

	// Cash account rules
	csp := expectMargin(100, []pnl.PnLLeg{opt(floe.Put, -1, 95, 2, 2)}, &MarginOptions{Account: AccountCash}, 9500, 9500, "csp cash")
	if csp.ProceedsApplied != 0 || csp.ShortProceeds != 200 {
		t.Fatalf("unexpected csp proceeds: %+v", csp)
	}
	refused, err := CalculateMarginRequirement(
		pnl.PnLPosition{Legs: []pnl.PnLLeg{opt(floe.Call, 1, 105, 1, 2), opt(floe.Call, -1, 100, 3, 2)}},
		pnl.PnLMarketContext{Spot: 100, AsOfTimestamp: asOf, RiskFreeRate: 0},
		&MarginOptions{Account: AccountCash},
	)
	if err != nil || refused.Permitted || !strings.Contains(refused.Reason, "Uncovered calls") {
		t.Fatalf("expected refused cash call spread, got %+v (err=%v)", refused, err)
	}
	expectMargin(
		433.35,
		[]pnl.PnLLeg{opt(floe.Put, 1, 425, 6.4, 2), opt(floe.Put, -1, 430, 7.8, 2)},
		&MarginOptions{Account: AccountCash, BroadBasedIndex: true, ExerciseStyle: ExerciseEuropean},
		1140,
		360,
		"european index spread in cash",
	)
}
