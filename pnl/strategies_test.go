package pnl

import (
	"math"
	"strings"
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

type expectedPayoff struct {
	breakEvens    []float64
	maxProfit     *float64 // nil means unlimited
	maxLoss       *float64 // nil means unlimited
	profitRegions []PnLRegion
	lossRegions   []PnLRegion
}

func TestScreenerStrategiesAtExpiration(t *testing.T) {
	now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
	market, strategies := exampleData(now, 354)
	posByID := func(id string) PnLPosition {
		for _, s := range strategies {
			if s.Position.ID == id {
				return s.Position
			}
		}
		t.Fatalf("missing strategy %s", id)
		return PnLPosition{}
	}
	K := func(id string, i int) float64 { return posByID(id).Legs[i].Strike }
	P := func(id string, i int) float64 { return posByID(id).Legs[i].EntryPrice }
	M := 100.0

	expectAnalytic := func(id string, p PnLPosition, e expectedPayoff) {
		t.Helper()
		front := int64(math.MaxInt64)
		for _, l := range p.Legs {
			if l.Type == LegTypeOption && l.ExpirationTimestamp < front {
				front = l.ExpirationTimestamp
			}
		}
		curve, err := CalculatePnLCurve(p, market, &PnLCurveOptions{
			PnLScenario: PnLScenario{EvaluationTimestamp: Int64(front)},
			PriceRange:  &PnLPriceRange{Min: 340, Max: 370, Points: 3},
		})
		if err != nil {
			t.Fatalf("%s curve err: %v", id, err)
		}
		be := curve.BreakEvens
		if be.Method != MethodAnalytic || !be.Complete || !be.Converged || len(be.Ranges) != 0 {
			t.Fatalf("%s unexpected breakEvens metadata: %+v", id, be)
		}
		if len(be.Prices) != len(e.breakEvens) {
			t.Fatalf("%s breakEven count %d != %d", id, len(be.Prices), len(e.breakEvens))
		}
		for i, want := range e.breakEvens {
			assertClose(t, be.Prices[i], want, 1e-9, id+".breakEven")
		}
		stats := curve.ExpirationStatistics
		if e.maxProfit == nil {
			if stats.MaxProfit.Kind != BoundUnlimited {
				t.Fatalf("%s expected unlimited maxProfit, got %+v", id, stats.MaxProfit)
			}
		} else {
			if stats.MaxProfit.Kind != BoundFinite {
				t.Fatalf("%s expected finite maxProfit, got %+v", id, stats.MaxProfit)
			}
			assertClose(t, stats.MaxProfit.Amount, *e.maxProfit, 1e-8, id+".maxProfit")
		}
		if e.maxLoss == nil {
			if stats.MaxLoss.Kind != BoundUnlimited {
				t.Fatalf("%s expected unlimited maxLoss, got %+v", id, stats.MaxLoss)
			}
		} else {
			if stats.MaxLoss.Kind != BoundFinite {
				t.Fatalf("%s expected finite maxLoss, got %+v", id, stats.MaxLoss)
			}
			assertClose(t, stats.MaxLoss.Amount, *e.maxLoss, 1e-8, id+".maxLoss")
		}
		if e.profitRegions != nil {
			assertRegionsEqual(t, stats.MaxProfitRegions, e.profitRegions, id+".profitRegions")
		}
		if e.lossRegions != nil {
			assertRegionsEqual(t, stats.MaxLossRegions, e.lossRegions, id+".lossRegions")
		}
	}

	expectAnalytic("CC", posByID("CC"), expectedPayoff{
		breakEvens:    []float64{market.Spot - P("CC", 1)},
		maxProfit:     Float64(M * (K("CC", 1) - market.Spot + P("CC", 1))),
		maxLoss:       Float64(M * (market.Spot - P("CC", 1))),
		profitRegions: []PnLRegion{{Min: K("CC", 1), Max: nil}},
		lossRegions:   []PnLRegion{{Min: 0, Max: Float64(0)}},
	})
	expectAnalytic("CSP", posByID("CSP"), expectedPayoff{
		breakEvens:    []float64{K("CSP", 0) - P("CSP", 0)},
		maxProfit:     Float64(M * P("CSP", 0)),
		maxLoss:       Float64(M * (K("CSP", 0) - P("CSP", 0))),
		profitRegions: []PnLRegion{{Min: K("CSP", 0), Max: nil}},
		lossRegions:   []PnLRegion{{Min: 0, Max: Float64(0)}},
	})
	expectAnalytic("LC", posByID("LC"), expectedPayoff{
		breakEvens:  []float64{K("LC", 0) + P("LC", 0)},
		maxProfit:   nil,
		maxLoss:     Float64(M * P("LC", 0)),
		lossRegions: []PnLRegion{{Min: 0, Max: Float64(K("LC", 0))}},
	})
	expectAnalytic("LP", posByID("LP"), expectedPayoff{
		breakEvens:    []float64{K("LP", 0) - P("LP", 0)},
		maxProfit:     Float64(M * (K("LP", 0) - P("LP", 0))),
		maxLoss:       Float64(M * P("LP", 0)),
		profitRegions: []PnLRegion{{Min: 0, Max: Float64(0)}},
		lossRegions:   []PnLRegion{{Min: K("LP", 0), Max: nil}},
	})
	{
		debit := P("CDS", 0) - P("CDS", 1)
		expectAnalytic("CDS", posByID("CDS"), expectedPayoff{
			breakEvens:    []float64{K("CDS", 0) + debit},
			maxProfit:     Float64(M * (K("CDS", 1) - K("CDS", 0) - debit)),
			maxLoss:       Float64(M * debit),
			profitRegions: []PnLRegion{{Min: K("CDS", 1), Max: nil}},
			lossRegions:   []PnLRegion{{Min: 0, Max: Float64(K("CDS", 0))}},
		})
	}
	{
		credit := P("CCS", 0) - P("CCS", 1)
		expectAnalytic("CCS", posByID("CCS"), expectedPayoff{
			breakEvens:    []float64{K("CCS", 0) + credit},
			maxProfit:     Float64(M * credit),
			maxLoss:       Float64(M * (K("CCS", 1) - K("CCS", 0) - credit)),
			profitRegions: []PnLRegion{{Min: 0, Max: Float64(K("CCS", 0))}},
			lossRegions:   []PnLRegion{{Min: K("CCS", 1), Max: nil}},
		})
	}
	{
		debit := P("PDS", 0) - P("PDS", 1)
		expectAnalytic("PDS", posByID("PDS"), expectedPayoff{
			breakEvens:    []float64{K("PDS", 0) - debit},
			maxProfit:     Float64(M * (K("PDS", 0) - K("PDS", 1) - debit)),
			maxLoss:       Float64(M * debit),
			profitRegions: []PnLRegion{{Min: 0, Max: Float64(K("PDS", 1))}},
			lossRegions:   []PnLRegion{{Min: K("PDS", 0), Max: nil}},
		})
	}
	{
		credit := P("PCS", 0) - P("PCS", 1)
		expectAnalytic("PCS", posByID("PCS"), expectedPayoff{
			breakEvens:    []float64{K("PCS", 0) - credit},
			maxProfit:     Float64(M * credit),
			maxLoss:       Float64(M * (K("PCS", 0) - K("PCS", 1) - credit)),
			profitRegions: []PnLRegion{{Min: K("PCS", 0), Max: nil}},
			lossRegions:   []PnLRegion{{Min: 0, Max: Float64(K("PCS", 1))}},
		})
	}
	{
		debit := P("LSTRAD", 0) + P("LSTRAD", 1)
		k := K("LSTRAD", 0)
		expectAnalytic("LSTRAD", posByID("LSTRAD"), expectedPayoff{
			breakEvens:  []float64{k - debit, k + debit},
			maxProfit:   nil,
			maxLoss:     Float64(M * debit),
			lossRegions: []PnLRegion{{Min: k, Max: Float64(k)}},
		})
	}
	{
		debit := P("LSTRANGLE", 0) + P("LSTRANGLE", 1)
		expectAnalytic("LSTRANGLE", posByID("LSTRANGLE"), expectedPayoff{
			breakEvens:  []float64{K("LSTRANGLE", 0) - debit, K("LSTRANGLE", 1) + debit},
			maxProfit:   nil,
			maxLoss:     Float64(M * debit),
			lossRegions: []PnLRegion{{Min: K("LSTRANGLE", 0), Max: Float64(K("LSTRANGLE", 1))}},
		})
	}
	expectAnalytic("LEAPS", posByID("LEAPS"), expectedPayoff{
		breakEvens: []float64{K("LEAPS", 0) + P("LEAPS", 0)},
		maxProfit:  nil,
		maxLoss:    Float64(M * P("LEAPS", 0)),
	})
	expectAnalytic("PLEAPS", posByID("PLEAPS"), expectedPayoff{
		breakEvens: []float64{K("PLEAPS", 0) - P("PLEAPS", 0)},
		maxProfit:  Float64(M * (K("PLEAPS", 0) - P("PLEAPS", 0))),
		maxLoss:    Float64(M * P("PLEAPS", 0)),
	})
	{
		credit := P("IC", 1) + P("IC", 2) - P("IC", 0) - P("IC", 3)
		width := math.Max(K("IC", 1)-K("IC", 0), K("IC", 3)-K("IC", 2))
		expectAnalytic("IC", posByID("IC"), expectedPayoff{
			breakEvens:    []float64{K("IC", 1) - credit, K("IC", 2) + credit},
			maxProfit:     Float64(M * credit),
			maxLoss:       Float64(M * (width - credit)),
			profitRegions: []PnLRegion{{Min: K("IC", 1), Max: Float64(K("IC", 2))}},
			lossRegions:   []PnLRegion{{Min: 0, Max: Float64(K("IC", 0))}, {Min: K("IC", 3), Max: nil}},
		})
	}
	{
		debit := P("BF", 0) - 2*P("BF", 1) + P("BF", 2)
		expectAnalytic("BF", posByID("BF"), expectedPayoff{
			breakEvens:    []float64{K("BF", 0) + debit, K("BF", 2) - debit},
			maxProfit:     Float64(M * (K("BF", 1) - K("BF", 0) - debit)),
			maxLoss:       Float64(M * debit),
			profitRegions: []PnLRegion{{Min: K("BF", 1), Max: Float64(K("BF", 1))}},
			lossRegions:   []PnLRegion{{Min: 0, Max: Float64(K("BF", 0))}, {Min: K("BF", 2), Max: nil}},
		})
	}

	// Calendar strategies vs Black-Scholes oracle
	for _, id := range []string{"LCCS", "LPCS", "SCCS", "SPCS"} {
		p := posByID(id)
		front, back := p.Legs[0], p.Legs[1]
		remYears := float64(back.ExpirationTimestamp-front.ExpirationTimestamp) / floe.MillisecondsPerYear
		oracle := func(spot float64) float64 {
			sign := 1.0
			if front.OptionType == floe.Put {
				sign = -1.0
			}
			frontPay := math.Max(0, sign*(spot-front.Strike))
			backPrice := blackscholes.BlackScholes(floe.BlackScholesParams{
				Spot:          spot,
				Strike:        back.Strike,
				OptionType:    back.OptionType,
				Volatility:    *back.ImpliedVolatility,
				TimeToExpiry:  remYears,
				RiskFreeRate:  market.RiskFreeRate,
				DividendYield: market.DividendYield,
			})
			return M*front.Quantity*(frontPay-front.EntryPrice) + M*back.Quantity*(backPrice-back.EntryPrice)
		}
		curve, err := CalculatePnLCurve(p, market, &PnLCurveOptions{
			PnLScenario: PnLScenario{EvaluationTimestamp: Int64(front.ExpirationTimestamp)},
			PriceRange:  &PnLPriceRange{Min: 300, Max: 410, Points: 3},
		})
		if err != nil {
			t.Fatalf("%s err: %v", id, err)
		}
		if curve.Scenario.Horizon != HorizonFrontExpiration {
			t.Fatalf("%s expected frontExpiration", id)
		}
		if curve.ExpirationStatistics.MaxProfit.Kind != BoundUnavailable {
			t.Fatalf("%s expected unavailable lifetime bounds", id)
		}
		be := curve.BreakEvens
		if len(be.Prices) != 2 {
			t.Fatalf("%s expected 2 roots, got %v", id, be.Prices)
		}
		for _, root := range be.Prices {
			if math.Abs(oracle(root)) >= 1e-6 {
				t.Fatalf("%s root residual too high: %v", id, oracle(root))
			}
			if floatSign(oracle(root-0.01)) != -floatSign(oracle(root+0.01)) {
				t.Fatalf("%s root is not a genuine sign crossing", id)
			}
		}
		mid := oracle((be.Prices[0] + be.Prices[1]) / 2)
		if strings.HasPrefix(id, "L") && !(mid > 0) {
			t.Fatalf("%s expected positive center pnl", id)
		}
		if strings.HasPrefix(id, "S") && !(mid < 0) {
			t.Fatalf("%s expected negative center pnl", id)
		}
	}
}
