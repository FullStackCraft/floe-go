package pnl

import (
	"math"
	"strings"
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

func TestExactAndNumericalBreakEvens(t *testing.T) {
	now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + 7*testDayMs
	market := PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}
	leg := func(optType floe.OptionType, strike, quantity, entryPrice float64) PnLLeg {
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          optType,
			Strike:              strike,
			Quantity:            quantity,
			EntryPrice:          entryPrice,
			ExpirationTimestamp: expiry,
			ImpliedVolatility:   Float64(0.25),
		}
	}
	atExpiry := func(p PnLPosition) *PnLCurveResult {
		c, err := CalculatePnLCurve(p, market, &PnLCurveOptions{
			PnLScenario: PnLScenario{EvaluationTimestamp: Int64(expiry)},
			PriceRange:  &PnLPriceRange{Min: 300, Max: 400, Points: 2},
		})
		if err != nil {
			t.Fatalf("atExpiry err: %v", err)
		}
		return c
	}
	payoff := func(p PnLPosition, spot float64) float64 {
		total := -p.Fees
		for _, l := range p.Legs {
			if l.Type == LegTypeStock {
				total += l.Quantity * (spot - l.EntryPrice)
			} else {
				mult := 100.0
				if l.Multiplier != nil {
					mult = *l.Multiplier
				}
				var intr float64
				if l.OptionType == floe.Call {
					intr = math.Max(0, spot-l.Strike)
				} else {
					intr = math.Max(0, l.Strike-spot)
				}
				total += l.Quantity * mult * (intr - l.EntryPrice)
			}
		}
		return total
	}

	// Floating-point spread width = debit -> unbounded zero interval, not 3e-13 profit
	cSpread := atExpiry(PnLPosition{Legs: []PnLLeg{leg(floe.Call, 100.1, 1, 0.7), leg(floe.Call, 100.8, -1, 0)}})
	if len(cSpread.BreakEvens.Prices) != 0 {
		t.Fatalf("expected no isolated roots, got %v", cSpread.BreakEvens.Prices)
	}
	assertRegionsEqual(t, cSpread.BreakEvens.Ranges, []PnLRegion{{Min: 100.8, Max: nil}}, "zero interval")
	assertClose(t, cSpread.ExpirationStatistics.MaxProfit.Amount, 0, 1e-12, "maxProfit 0")

	// 400 seeded random positions
	seed := int64(20261130)
	random := func() float64 {
		seed = (seed*1103515245 + 12345) % 2147483648
		return float64(seed) / 2147483648.0
	}
	for trial := 0; trial < 400; trial++ {
		var legs []PnLLeg
		n := 1 + int(math.Floor(random()*4))
		for i := 0; i < n; i++ {
			if random() < 0.15 {
				q := 100.0
				if random() < 0.5 {
					q = -100.0
				}
				entry := math.Round((340+random()*30)*100) / 100
				legs = append(legs, PnLLeg{Type: LegTypeStock, Quantity: q, EntryPrice: entry})
			} else {
				var premium float64
				if random() < 0.5 {
					premium = math.Round(random()*12*100) / 100
				} else {
					premium = random() * 12
				}
				side := floe.Put
				if random() < 0.5 {
					side = floe.Call
				}
				strike := 330 + 5*math.Floor(random()*10)
				qty := float64(1 + int(math.Floor(random()*3)))
				if random() < 0.5 {
					qty = -qty
				}
				legs = append(legs, leg(side, strike, qty, premium))
			}
		}
		fees := 0.0
		if random() < 0.3 {
			fees = math.Round(random()*3*100) / 100
		}
		p := PnLPosition{Legs: legs, Fees: fees}
		be := atExpiry(p).BreakEvens
		scale := 1e-9 * (1 + math.Abs(payoff(p, 0)))
		for _, root := range be.Prices {
			if math.Abs(payoff(p, root)) >= scale+1e-9*root*300 {
				t.Fatalf("trial %d root %v not zero: %v", trial, root, payoff(p, root))
			}
		}
		for _, r := range be.Ranges {
			probe := r.Min + 50
			if r.Max != nil {
				probe = (r.Min + *r.Max) / 2
			}
			if math.Abs(payoff(p, probe)) >= scale {
				t.Fatalf("trial %d range not zero: %v", trial, payoff(p, probe))
			}
		}
		for s := 0.0; s < 700; s += 0.5 {
			a, b := payoff(p, s), payoff(p, s+0.5)
			if floatSign(a)*floatSign(b) < 0 {
				found := false
				for _, x := range be.Prices {
					if x >= s && x <= s+0.5 {
						found = true
					}
				}
				for _, r := range be.Ranges {
					if r.Min <= s+0.5 && (r.Max == nil || *r.Max >= s) {
						found = true
					}
				}
				if !found {
					t.Fatalf("trial %d missed crossing in [%v, %v]", trial, s, s+0.5)
				}
			}
		}
	}

	// Numerical tangent root without sign change
	tYears := 7.0 / 365.0
	sigma := 0.25
	peak := 355 * math.Exp(-(market.RiskFreeRate-market.DividendYield+(sigma*sigma)/2)*tYears)
	bs := func(optType floe.OptionType) float64 {
		return blackscholes.BlackScholes(floe.BlackScholesParams{
			Spot: peak, Strike: 355, OptionType: optType, Volatility: sigma,
			TimeToExpiry: tYears, RiskFreeRate: market.RiskFreeRate, DividendYield: market.DividendYield,
		})
	}
	tuned := PnLPosition{Legs: []PnLLeg{leg(floe.Call, 355, -1, bs(floe.Call)), leg(floe.Put, 355, -1, bs(floe.Put))}}
	tunedCurve, err := CalculatePnLCurve(tuned, market, &PnLCurveOptions{
		PriceRange: &PnLPriceRange{Min: 300, Max: 410, Points: 7},
	})
	if err != nil {
		t.Fatalf("tuned err: %v", err)
	}
	if len(tunedCurve.BreakEvens.Prices) != 1 {
		t.Fatalf("expected 1 tangent root, got %v", tunedCurve.BreakEvens.Prices)
	}
	assertClose(t, tunedCurve.BreakEvens.Prices[0], peak, 1e-3, "tangent peak")

	// Reject bad rootSearch tolerances
	prep, _ := PreparePnLPosition(PnLPosition{Legs: []PnLLeg{leg(floe.Call, 355, 1, 4.5)}}, market)
	if _, err := prep.CalculateCurve(&PnLCurveOptions{RootSearch: &PnLRootSearch{Samples: Int(2)}}); err == nil || !strings.Contains(err.Error(), "root samples") {
		t.Fatalf("expected root samples error, got %v", err)
	}
	if _, err := prep.CalculateCurve(&PnLCurveOptions{RootSearch: &PnLRootSearch{SpotTolerance: Float64(0)}}); err == nil || !strings.Contains(err.Error(), "tolerance") {
		t.Fatalf("expected tolerance error, got %v", err)
	}
}
