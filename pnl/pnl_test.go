package pnl

import (
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

func assertClose(t *testing.T, got, want, tol float64, label string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.15g, want %.15g (tol %g)", label, got, want, tol)
	}
}

func assertRegionsEqual(t *testing.T, got, want []PnLRegion, label string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: region count %d != %d (%+v vs %+v)", label, len(got), len(want), got, want)
	}
	for i := range want {
		assertClose(t, got[i].Min, want[i].Min, 1e-9, label+".min")
		if (got[i].Max == nil) != (want[i].Max == nil) {
			t.Fatalf("%s[%d]: max nil mismatch (%v vs %v)", label, i, got[i].Max, want[i].Max)
		}
		if want[i].Max != nil {
			assertClose(t, *got[i].Max, *want[i].Max, 1e-9, label+".max")
		}
	}
}

func TestUnroundedBSMAndParity(t *testing.T) {
	b := floe.BlackScholesParams{
		Spot:         100,
		Strike:       100,
		Volatility:   0.2,
		TimeToExpiry: 1,
		RiskFreeRate: 0.05,
		OptionType:   floe.Call,
	}
	assertClose(t, blackscholes.BlackScholes(b), 10.450583572185565, 1e-11, "ATM BSM")

	callDiv := b
	callDiv.DividendYield = 0.02
	putDiv := callDiv
	putDiv.OptionType = floe.Put
	assertClose(t, blackscholes.BlackScholes(callDiv)-blackscholes.BlackScholes(putDiv), 100*(math.Exp(-0.02)-math.Exp(-0.05)), 1e-12, "parity")

	zeroVol := b
	zeroVol.Volatility = 0
	assertClose(t, blackscholes.BlackScholes(zeroVol), 100*(1-math.Exp(-0.05)), 1e-12, "zero vol")

	zeroSpotPut := b
	zeroSpotPut.Spot = 0
	zeroSpotPut.OptionType = floe.Put
	assertClose(t, blackscholes.BlackScholes(zeroSpotPut), 100*math.Exp(-0.05), 1e-12, "zero spot put")

	nearExp := b
	nearExp.Spot = 110
	nearExp.TimeToExpiry = 1e-14
	assertClose(t, blackscholes.BlackScholes(nearExp), 10, 1e-10, "near expiry")

	tinySpot := b
	tinySpot.Spot = 1e-200
	if blackscholes.BlackScholes(tinySpot) != 0 {
		t.Fatalf("expected 0 for tiny spot")
	}
	hugeSpot := b
	hugeSpot.Spot = 1e200
	if blackscholes.BlackScholes(hugeSpot) != 1e200 {
		t.Fatalf("expected 1e200 for huge spot")
	}

	if blackscholes.CalculateGreeks(b).Price != 10.45 {
		t.Fatalf("CalculateGreeks.Price should remain rounded to 10.45")
	}
	assertClose(t, blackscholes.CalculateImpliedVolatility(blackscholes.BlackScholes(b), 100, 100, 0.05, 0, 1, floe.Call), 20, 1e-5, "IV inversion")

	invalids := []floe.BlackScholesParams{
		{Spot: -1, Strike: 100, Volatility: 0.2, TimeToExpiry: 1, RiskFreeRate: 0.05, OptionType: floe.Call},
		{Spot: 100, Strike: 100, Volatility: -1, TimeToExpiry: 1, RiskFreeRate: 0.05, OptionType: floe.Call},
		{Spot: 100, Strike: 100, Volatility: 0.2, TimeToExpiry: -1, RiskFreeRate: 0.05, OptionType: floe.Call},
		{Spot: 100, Strike: math.NaN(), Volatility: 0.2, TimeToExpiry: 1, RiskFreeRate: 0.05, OptionType: floe.Call},
		{Spot: 100, Strike: 100, Volatility: 0.2, TimeToExpiry: 1, RiskFreeRate: math.Inf(1), OptionType: floe.Call},
	}
	for _, inv := range invalids {
		if _, err := blackscholes.BlackScholesPrice(inv); err == nil {
			t.Fatalf("expected error for invalid params %+v", inv)
		}
	}
}

func TestSignedIntrinsicAndFees(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + testYearMs
	market := PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0}
	opt := func(side floe.OptionType, q, k, entry float64) PnLLeg {
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          side,
			Quantity:            q,
			Strike:              k,
			EntryPrice:          entry,
			ExpirationTimestamp: expiry,
			ImpliedVolatility:   Float64(0.2),
		}
	}

	cases := []struct {
		leg    PnLLeg
		spot   float64
		profit float64
	}{
		{opt(floe.Call, 1, 100, 5), 105, 0},
		{opt(floe.Call, -1, 100, 5), 115, -1000},
		{opt(floe.Put, 1, 100, 5), 0, 9500},
		{opt(floe.Put, -1, 100, 5), 0, -9500},
		{PnLLeg{Type: LegTypeStock, Quantity: -3, EntryPrice: 100}, 80, 60},
		{func() PnLLeg { l := opt(floe.Call, 1, 100, 5); l.Multiplier = Float64(10); return l }(), 120, 150},
	}

	for _, tc := range cases {
		res, err := CalculatePnL(
			PnLPosition{Legs: []PnLLeg{tc.leg}, Fees: 2},
			market,
			&PnLPointOptions{
				PnLScenario: PnLScenario{
					Spot:                Float64(tc.spot),
					EvaluationTimestamp: Int64(expiry),
					VolatilityResolver: func(PnLVolatilityContext) float64 {
						panic("expired leg requested IV")
					},
				},
				PnLOutputOptions: PnLOutputOptions{IncludeLegBreakdown: true},
			},
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertClose(t, res.PnL, tc.profit-2, 1e-12, "pnl")
		assertClose(t, res.Legs[0].PnL, tc.profit, 1e-12, "leg pnl")
		assertClose(t, res.PositionValue-res.TotalEntryCost-2, res.PnL, 1e-12, "accounting")
	}
}

func TestGlobalBoundsAndExactRoots(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + testYearMs
	market := PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0}
	opt := func(side floe.OptionType, q, k, entry float64) PnLLeg {
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          side,
			Quantity:            q,
			Strike:              k,
			EntryPrice:          entry,
			ExpirationTimestamp: expiry,
			ImpliedVolatility:   Float64(0.2),
		}
	}
	stock := func(q float64) PnLLeg { return PnLLeg{Type: LegTypeStock, Quantity: q, EntryPrice: 100} }
	stats := func(legs ...PnLLeg) *PnLCurveResult {
		res, err := CalculatePnLCurve(
			PnLPosition{ID: "trade", Legs: legs},
			market,
			&PnLCurveOptions{
				PnLScenario: PnLScenario{EvaluationTimestamp: Int64(expiry)},
				PriceRange:  &PnLPriceRange{Min: 80, Max: 120, Points: 3},
			},
		)
		if err != nil {
			t.Fatalf("curve err: %v", err)
		}
		return res
	}

	if stats(opt(floe.Call, -1, 100, 5)).ExpirationStatistics.MaxLoss.Kind != BoundUnlimited {
		t.Fatalf("expected unlimited short call loss")
	}
	covered := stats(stock(100), opt(floe.Call, -1, 100, 5))
	assertClose(t, covered.ExpirationStatistics.MaxProfit.Amount, 500, 1e-9, "covered max profit")
	assertClose(t, covered.ExpirationStatistics.MaxLoss.Amount, 9500, 1e-9, "covered max loss")
	assertRegionsEqual(t, covered.ExpirationStatistics.MaxProfitRegions, []PnLRegion{{Min: 100, Max: nil}}, "covered profit")
	assertRegionsEqual(t, covered.ExpirationStatistics.MaxLossRegions, []PnLRegion{{Min: 0, Max: Float64(0)}}, "covered loss")

	if stats(opt(floe.Call, 1, 100, 5)).ExpirationStatistics.MaxProfit.Kind != BoundUnlimited {
		t.Fatalf("expected unlimited long call profit")
	}
	straddle := stats(opt(floe.Call, 1, 100, 5), opt(floe.Put, 1, 100, 5))
	if len(straddle.BreakEvens.Prices) != 2 || straddle.BreakEvens.Prices[0] != 90 || straddle.BreakEvens.Prices[1] != 110 {
		t.Fatalf("unexpected straddle break-evens: %+v", straddle.BreakEvens.Prices)
	}
	farCall := stats(opt(floe.Call, 1, 150, 20))
	if len(farCall.BreakEvens.Prices) != 1 || farCall.BreakEvens.Prices[0] != 170 {
		t.Fatalf("expected [170] outside plotted domain, got %+v", farCall.BreakEvens.Prices)
	}
	zeroCall := stats(opt(floe.Call, 1, 100, 0))
	assertRegionsEqual(t, zeroCall.BreakEvens.Ranges, []PnLRegion{{Min: 0, Max: Float64(100)}}, "zero entry call")
	flat := stats(opt(floe.Call, 1, 100, 5), opt(floe.Call, -1, 100, 5))
	if len(flat.BreakEvens.Prices) != 0 {
		t.Fatalf("expected empty prices on flat zero position")
	}
	assertRegionsEqual(t, flat.BreakEvens.Ranges, []PnLRegion{{Min: 0, Max: nil}}, "flat zero ranges")
}

func TestVolatilityModelsCalendarAndConcurrency(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + testYearMs
	market := PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0}

	leg := PnLLeg{
		Type:                LegTypeOption,
		OptionType:          floe.Call,
		Quantity:            1,
		Strike:              100,
		EntryPrice:          5,
		ExpirationTimestamp: expiry,
	}
	surface := floe.IVSurface{
		PutCall:        floe.Call,
		ExpirationDate: expiry,
		Strikes:        []float64{80, 100, 120},
		SmoothedIVs:    []float64{40, 30, 20},
	}
	prep, err := PreparePnLPosition(PnLPosition{Legs: []PnLLeg{leg}}, PnLMarketContext{
		Spot:          100,
		AsOfTimestamp: now,
		RiskFreeRate:  0,
		IVSurfaces:    []floe.IVSurface{surface},
	})
	if err != nil {
		t.Fatalf("prepare err: %v", err)
	}
	surface.SmoothedIVs[1] = 99 // Mutating caller slice must not affect prepared position

	ivAt := func(s PnLScenario) float64 {
		pt, err := prep.CalculatePoint(&PnLPointOptions{
			PnLScenario:      s,
			PnLOutputOptions: PnLOutputOptions{IncludeLegBreakdown: true},
		})
		if err != nil {
			t.Fatalf("point err: %v", err)
		}
		return *pt.Legs[0].ImpliedVolatility
	}

	assertClose(t, ivAt(PnLScenario{Spot: Float64(125)}), 0.3, 1e-12, "constant")
	assertClose(t, ivAt(PnLScenario{Spot: Float64(125), VolatilityModel: &PnLVolatilityModel{Kind: ModelStickyStrike}, VolatilityShift: -0.05}), 0.25, 1e-12, "stickyStrike")
	assertClose(t, ivAt(PnLScenario{Spot: Float64(125), VolatilityModel: &PnLVolatilityModel{Kind: ModelStickyMoneyness}}), 0.4, 1e-12, "stickyMoneyness")

	ret := math.Log(1.25)
	dynModel := &PnLVolatilityModel{Kind: ModelDynamic, BetaReturn: -0.2, BetaAbsReturn: 0.1, Skew: 0.3, Curvature: 2}
	dynIV := ivAt(PnLScenario{Spot: Float64(125), VolatilityModel: dynModel, VolatilityShift: 0.05})
	assertClose(t, dynIV, 0.45-0.4*ret+2*ret*ret, 1e-12, "dynamic")

	smileRes, err := prep.ResolveSmile(0, []float64{100}, &PnLScenario{Spot: Float64(125), VolatilityModel: dynModel, VolatilityShift: 0.05})
	if err != nil {
		t.Fatalf("smile err: %v", err)
	}
	assertClose(t, smileRes.ImpliedVolatilities[0], dynIV, 1e-12, "resolveSmile")

	assertClose(t, ivAt(PnLScenario{Spot: Float64(125), VolatilityModel: &PnLVolatilityModel{Kind: ModelCoupled, BetaReturn: -0.5}}), 0.3-0.5*ret, 1e-12, "coupled")
	assertClose(t, ivAt(PnLScenario{VolatilityShift: -1}), 0, 1e-12, "floor at zero")

	missing, err := PreparePnLPosition(PnLPosition{Legs: []PnLLeg{leg}}, market)
	if err != nil {
		t.Fatalf("prepare missing err: %v", err)
	}
	if _, err := missing.CalculatePoint(nil); err == nil || !strings.Contains(err.Error(), "Missing IV") {
		t.Fatalf("expected Missing IV error, got %v", err)
	}
	ptCustom, err := missing.CalculatePoint(&PnLPointOptions{
		PnLScenario: PnLScenario{
			VolatilityResolver: func(ctx PnLVolatilityContext) float64 {
				if ctx.BaseIV != nil {
					return *ctx.BaseIV
				}
				return 0.2
			},
		},
	})
	if err != nil {
		t.Fatalf("custom resolver err: %v", err)
	}
	assertClose(t, ptCustom.PnL, 296.55674554, 1e-7, "custom resolver pnl")

	// Concurrent goroutine evaluation check (-race safe)
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			shift := float64(idx-8) * 0.01
			c, err := prep.CalculateCurve(&PnLCurveOptions{
				PnLScenario:      PnLScenario{VolatilityShift: shift},
				PnLOutputOptions: PnLOutputOptions{IncludeGreeks: true, IncludeExpirationCurve: true},
				PriceRange:       &PnLPriceRange{Min: 80, Max: 120, Points: 25},
			})
			if err != nil || len(c.Points) == 0 {
				t.Errorf("concurrent curve failed: %v", err)
			}
		}(g)
	}
	wg.Wait()
}

func TestSurfacePermutationsAndEnvelopes(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
	expiry := now + testYearMs
	market := PnLMarketContext{Spot: 100, AsOfTimestamp: now, RiskFreeRate: 0}
	pos := PnLPosition{
		ID: "trade",
		Legs: []PnLLeg{
			{Type: LegTypeOption, OptionType: floe.Call, Quantity: -1, Strike: 100, EntryPrice: 5, ExpirationTimestamp: expiry, ImpliedVolatility: Float64(0.2)},
			{Type: LegTypeOption, OptionType: floe.Put, Quantity: 2, Strike: 90, EntryPrice: 5, ExpirationTimestamp: expiry, ImpliedVolatility: Float64(0.2)},
		},
	}
	prep, err := PreparePnLPosition(pos, market)
	if err != nil {
		t.Fatalf("prep err: %v", err)
	}
	spots := []float64{85, 100, 115}
	shifts := []float64{-0.15, 0, 0.3}
	var stresses []PnLScenario
	for _, sh := range shifts {
		stresses = append(stresses, PnLScenario{VolatilityShift: sh})
	}
	env, err := prep.CalculateEnvelope(&PnLCurveOptions{Spots: spots}, stresses)
	if err != nil {
		t.Fatalf("env err: %v", err)
	}
	for i, spot := range spots {
		minExp := math.Inf(1)
		maxExp := math.Inf(-1)
		for _, sh := range shifts {
			pt, err := CalculatePnL(pos, market, &PnLPointOptions{PnLScenario: PnLScenario{Spot: Float64(spot), VolatilityShift: sh}})
			if err != nil {
				t.Fatalf("pt err: %v", err)
			}
			minExp = math.Min(minExp, pt.PnL)
			maxExp = math.Max(maxExp, pt.PnL)
		}
		assertClose(t, env.MinPnL[i], minExp, 1e-12, "env min")
		assertClose(t, env.MaxPnL[i], maxExp, 1e-12, "env max")
	}

	axes := map[PnLScenarioDimension][]float64{
		DimensionSpot:            spots,
		DimensionTime:            {float64(now), float64(expiry)},
		DimensionVolatilityShift: shifts,
	}
	perms := [][2]PnLScenarioDimension{
		{DimensionTime, DimensionSpot},
		{DimensionSpot, DimensionTime},
		{DimensionVolatilityShift, DimensionSpot},
		{DimensionSpot, DimensionVolatilityShift},
		{DimensionTime, DimensionVolatilityShift},
		{DimensionVolatilityShift, DimensionTime},
	}
	for _, dims := range perms {
		xd, yd := dims[0], dims[1]
		surf, err := CalculatePnLSurface(pos, market, PnLSurfaceOptions{
			X: PnLScenarioAxis{Dimension: xd, Values: axes[xd]},
			Y: PnLScenarioAxis{Dimension: yd, Values: axes[yd]},
		})
		if err != nil {
			t.Fatalf("surf err: %v", err)
		}
		idx := 0
		for _, yv := range axes[yd] {
			for _, xv := range axes[xd] {
				scen := PnLScenario{}
				apply := func(d PnLScenarioDimension, val float64) {
					switch d {
					case DimensionSpot:
						scen.Spot = Float64(val)
					case DimensionTime:
						scen.EvaluationTimestamp = Int64(int64(val))
					case DimensionVolatilityShift:
						scen.VolatilityShift = val
					}
				}
				apply(xd, xv)
				apply(yd, yv)
				pt, err := prep.CalculatePoint(&PnLPointOptions{PnLScenario: scen})
				if err != nil {
					t.Fatalf("pt err: %v", err)
				}
				assertClose(t, surf.PnL[idx], pt.PnL, 1e-12, "surface cell")
				idx++
			}
		}
	}
}
