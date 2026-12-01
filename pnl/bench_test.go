package pnl

import (
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

var benchSink float64

func benchSetup() (int64, int64, PnLMarketContext, PnLPosition, PnLPosition) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + 7*testDayMs
	market := PnLMarketContext{AsOfTimestamp: now, Spot: 100, RiskFreeRate: 0.04}
	opt := func(strike, quantity float64) PnLLeg {
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          floe.Call,
			Quantity:            quantity,
			Strike:              strike,
			ExpirationTimestamp: expiry,
			EntryPrice:          3,
			ImpliedVolatility:   Float64(0.25),
		}
	}
	single := PnLPosition{Legs: []PnLLeg{opt(100, 1)}}
	four := PnLPosition{Legs: []PnLLeg{opt(90, 1), opt(95, -1), opt(105, -1), opt(110, 1)}}
	return now, expiry, market, single, four
}

func runBatchBench(b *testing.B, n, points int, pos PnLPosition, expiryOnly, dynamic bool) {
	now, expiry, market, _, _ := benchSetup()
	items := make([]PnLBatchItem, n)
	for i := 0; i < n; i++ {
		prep, err := PreparePnLPosition(pos, market)
		if err != nil {
			b.Fatal(err)
		}
		items[i] = PnLBatchItem{Prepared: prep}
	}
	evalTs := now
	if expiryOnly {
		evalTs = expiry
	}
	model := &PnLVolatilityModel{Kind: ModelConstant}
	if dynamic {
		model = &PnLVolatilityModel{Kind: ModelCoupled, BetaReturn: -0.2, BetaAbsReturn: 0.3}
	}
	opts := &PnLBatchOptions{
		PnLCurveOptions: PnLCurveOptions{
			PnLScenario: PnLScenario{
				EvaluationTimestamp: Int64(evalTs),
				VolatilityModel:     model,
			},
			PnLOutputOptions: PnLOutputOptions{
				IncludeBreakEvens: Bool(false),
				IncludeStatistics: Bool(false),
			},
			PriceRange: &PnLPriceRange{Min: 75, Max: 125, Points: points},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := CalculatePnLCurves(items, opts)
		if err != nil {
			b.Fatal(err)
		}
		benchSink += res.PnL[len(res.PnL)-1]
	}
}

func BenchmarkBatchExpiration100x50_1Leg(b *testing.B) {
	_, _, _, single, _ := benchSetup()
	runBatchBench(b, 100, 50, single, true, false)
}

func BenchmarkBatchExpiration100x500_1Leg(b *testing.B) {
	_, _, _, single, _ := benchSetup()
	runBatchBench(b, 100, 500, single, true, false)
}

func BenchmarkBatchExpiration1000x500_1Leg(b *testing.B) {
	_, _, _, single, _ := benchSetup()
	runBatchBench(b, 1000, 500, single, true, false)
}

func BenchmarkBatchTheoretical100x500_1Leg(b *testing.B) {
	_, _, _, single, _ := benchSetup()
	runBatchBench(b, 100, 500, single, false, false)
}

func BenchmarkBatchTheoretical100x500_4Legs(b *testing.B) {
	_, _, _, _, four := benchSetup()
	runBatchBench(b, 100, 500, four, false, false)
}

func BenchmarkBatchCoupledIV100x500_4Legs(b *testing.B) {
	_, _, _, _, four := benchSetup()
	runBatchBench(b, 100, 500, four, false, true)
}

func BenchmarkCurveWithRootsAndStats501(b *testing.B) {
	_, _, market, single, _ := benchSetup()
	prep, _ := PreparePnLPosition(single, market)
	pr := PnLPriceRange{Min: 75, Max: 125, Points: 501}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := prep.CalculateCurve(&PnLCurveOptions{
			PnLScenario: PnLScenario{VolatilityShift: float64(i%100) * 0.0001},
			PriceRange:  &pr,
		})
		if err != nil {
			b.Fatal(err)
		}
		benchSink += c.Points[len(c.Points)-1].PnL
	}
}

func BenchmarkSurface200x100SpotTime(b *testing.B) {
	now, expiry, market, single, _ := benchSetup()
	prep, _ := PreparePnLPosition(single, market)
	spots, _ := buildGrid(PnLPriceRange{Min: 75, Max: 125, Points: 200})
	times, _ := buildGrid(PnLPriceRange{Min: float64(now), Max: float64(expiry), Points: 100})
	opts := PnLSurfaceOptions{
		X: PnLScenarioAxis{Dimension: DimensionSpot, Values: spots},
		Y: PnLScenarioAxis{Dimension: DimensionTime, Values: times},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := prep.CalculateSurface(opts)
		if err != nil {
			b.Fatal(err)
		}
		benchSink += s.MinPnL
	}
}

func BenchmarkBlackScholesPriceOnly100k(b *testing.B) {
	p := floe.BlackScholesParams{
		Spot: 100, Strike: 100, OptionType: floe.Call,
		RiskFreeRate: 0.04, Volatility: 0.25, TimeToExpiry: 7.0 / 365.0,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum := 0.0
		for j := 0; j < 100000; j++ {
			p.Spot = 90 + float64(j%200)/10.0
			sum += blackscholes.BlackScholes(p)
		}
		benchSink += sum
	}
}

func BenchmarkCalculateGreeks100k(b *testing.B) {
	p := floe.BlackScholesParams{
		Spot: 100, Strike: 100, OptionType: floe.Call,
		RiskFreeRate: 0.04, Volatility: 0.25, TimeToExpiry: 7.0 / 365.0,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum := 0.0
		for j := 0; j < 100000; j++ {
			p.Spot = 90 + float64(j%200)/10.0
			sum += blackscholes.CalculateGreeks(p).Price
		}
		benchSink += sum
	}
}
