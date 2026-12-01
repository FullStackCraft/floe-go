package pnl

import (
	"math"
	"strings"
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

func TestScenarioSensitivitiesAndRanges(t *testing.T) {
	now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + 30*testDayMs
	market := PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}
	leg := func(optType floe.OptionType, strike, quantity, iv float64) PnLLeg {
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          optType,
			Strike:              strike,
			Quantity:            quantity,
			EntryPrice:          5,
			ExpirationTimestamp: expiry,
			ImpliedVolatility:   Float64(iv),
		}
	}
	condor := PnLPosition{
		Legs: []PnLLeg{
			leg(floe.Put, 330, 1, 0.25),
			leg(floe.Put, 340, -1, 0.25),
			leg(floe.Call, 370, -1, 0.25),
			leg(floe.Call, 380, 1, 0.25),
		},
	}

	// Zero volatility prices discounted deterministic payoff
	tYears := float64(expiry-now) / floe.MillisecondsPerYear
	pZero, err := CalculatePnL(
		PnLPosition{Legs: []PnLLeg{leg(floe.Call, 340, 1, 0), leg(floe.Put, 370, 1, 0)}},
		market,
		&PnLPointOptions{
			PnLScenario:      PnLScenario{Spot: Float64(354)},
			PnLOutputOptions: PnLOutputOptions{IncludeLegBreakdown: true},
		},
	)
	if err != nil {
		t.Fatalf("zero vol err: %v", err)
	}
	forward := 354 * math.Exp(-0.004*tYears)
	assertClose(t, pZero.Legs[0].TheoreticalPrice, forward-340*math.Exp(-0.04*tYears), 1e-12, "zero vol call")
	assertClose(t, pZero.Legs[1].TheoreticalPrice, 370*math.Exp(-0.04*tYears)-forward, 1e-12, "zero vol put")

	// Fixed-IV Greeks vs scenarioSensitivities
	pFixed, err := CalculatePnL(condor, market, &PnLPointOptions{
		PnLScenario:      PnLScenario{Spot: Float64(350)},
		PnLOutputOptions: PnLOutputOptions{IncludeGreeks: true},
	})
	if err != nil {
		t.Fatalf("fixed greeks err: %v", err)
	}
	assertClose(t, pFixed.ScenarioSensitivities.Delta, pFixed.Greeks.Delta, 0.01, "delta match")
	assertClose(t, pFixed.ScenarioSensitivities.Gamma, pFixed.Greeks.Gamma, 0.01, "gamma match")

	// Coupled IV lowers rally delta below fixed-IV delta
	longCall := PnLPosition{Legs: []PnLLeg{leg(floe.Call, 355, 1, 0.25)}}
	coupled := PnLScenario{VolatilityModel: &PnLVolatilityModel{Kind: ModelCoupled, BetaReturn: -0.8}}
	pCoupled, err := CalculatePnL(longCall, market, &PnLPointOptions{
		PnLScenario: PnLScenario{
			Spot:            Float64(354),
			VolatilityModel: coupled.VolatilityModel,
		},
		PnLOutputOptions: PnLOutputOptions{IncludeGreeks: true},
	})
	if err != nil {
		t.Fatalf("coupled err: %v", err)
	}
	if !(pCoupled.ScenarioSensitivities.Delta < pCoupled.Greeks.Delta-5) {
		t.Fatalf("expected coupled delta < fixed delta - 5, got %v vs %v", pCoupled.ScenarioSensitivities.Delta, pCoupled.Greeks.Delta)
	}

	// Zero spot one-sided finite difference
	pZeroSpot, err := CalculatePnL(longCall, market, &PnLPointOptions{
		PnLScenario:      PnLScenario{Spot: Float64(0)},
		PnLOutputOptions: PnLOutputOptions{IncludeGreeks: true},
	})
	if err != nil || !isFinite(pZeroSpot.ScenarioSensitivities.Delta) || !isFinite(pZeroSpot.ScenarioSensitivities.Gamma) {
		t.Fatalf("zero spot sensitivities failed: %v", err)
	}

	// Default price range 2-sigma widening
	width := 2 * 0.25 * math.Sqrt(30.0/365.0)
	curveDefault, err := CalculatePnLCurve(condor, market, &PnLCurveOptions{
		PnLOutputOptions: PnLOutputOptions{IncludeBreakEvens: Bool(false)},
	})
	if err != nil {
		t.Fatalf("default curve err: %v", err)
	}
	assertClose(t, curveDefault.PriceRange.Min, 330*math.Exp(-width), 1e-9, "default min")
	assertClose(t, curveDefault.PriceRange.Max, 380*math.Exp(width), 1e-9, "default max")

	// Legacy CalculateImpliedVolatility non-panicking contract on NaN/Inf
	if blackscholes.CalculateImpliedVolatility(5, math.NaN(), 355, 0.04, 0, 0.1, floe.Call) != 0 {
		t.Fatalf("expected 0 IV for NaN spot")
	}
	if blackscholes.CalculateImpliedVolatility(math.Inf(1), 354, 355, 0.04, 0, 0.1, floe.Call) != 0 {
		t.Fatalf("expected 0 IV for Inf price")
	}

	// Illustrative AAPL dataset: every built-in model reproduces entry premiums at reference state
	mAAPL, strategies := exampleData(now, 354)
	for _, s := range strategies {
		prep, err := PreparePnLPosition(s.Position, mAAPL)
		if err != nil {
			t.Fatalf("%s prep err: %v", s.Position.ID, err)
		}
		for _, kind := range []PnLVolatilityModelKind{ModelConstant, ModelStickyStrike, ModelStickyMoneyness, ModelCoupled, ModelDynamic} {
			pt, err := prep.CalculatePoint(&PnLPointOptions{
				PnLScenario: PnLScenario{VolatilityModel: &PnLVolatilityModel{Kind: kind}},
			})
			if err != nil {
				t.Fatalf("%s %s err: %v", s.Position.ID, kind, err)
			}
			if math.Abs(pt.PnL) >= 1e-9 {
				t.Fatalf("%s %s expected 0 pnl at ref state, got %v", s.Position.ID, kind, pt.PnL)
			}
		}
	}

	// Reject invalid numbers
	if _, err := CalculatePnL(PnLPosition{Legs: []PnLLeg{leg(floe.Call, 0, 1, 0.25)}}, market, nil); err == nil || !strings.Contains(err.Error(), "strike") {
		t.Fatalf("expected strike error, got %v", err)
	}
	if _, err := CalculatePnL(condor, market, &PnLPointOptions{PnLScenario: PnLScenario{Spot: Float64(-1)}}); err == nil || !strings.Contains(err.Error(), "spot") {
		t.Fatalf("expected spot error, got %v", err)
	}
}
