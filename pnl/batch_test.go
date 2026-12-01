package pnl

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestBatchCurvesAndErrorModes(t *testing.T) {
	now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
	market, strategies := exampleData(now, 354)
	priceRange := PnLPriceRange{Min: 300, Max: 410, Points: 40}

	items := make([]PnLBatchItem, len(strategies))
	for i := range strategies {
		p := strategies[i].Position
		m := market
		items[i] = PnLBatchItem{Position: &p, Market: &m}
	}

	batch, err := CalculatePnLCurves(items, &PnLBatchOptions{
		PnLCurveOptions: PnLCurveOptions{
			PriceRange:       &priceRange,
			PnLOutputOptions: PnLOutputOptions{IncludeBreakEvens: Bool(false), IncludeStatistics: Bool(false)},
		},
	})
	if err != nil {
		t.Fatalf("batch err: %v", err)
	}
	if len(batch.Grids) != 1 {
		t.Fatalf("expected 1 shared grid, got %d", len(batch.Grids))
	}
	if batch.PointsPerCurve == nil || *batch.PointsPerCurve != 40 {
		t.Fatalf("expected PointsPerCurve=40, got %v", batch.PointsPerCurve)
	}
	if len(batch.PnL) != 40*len(strategies) {
		t.Fatalf("unexpected packed pnl len %d", len(batch.PnL))
	}

	for i, s := range strategies {
		row := batch.Rows[i]
		if row.Offset != 40*i || row.Length != 40 || row.GridIndex != 0 {
			t.Fatalf("unexpected row %d layout: %+v", i, row)
		}
		single, err := CalculatePnLCurve(s.Position, market, &PnLCurveOptions{
			Spots:            batch.Grids[0],
			PnLOutputOptions: PnLOutputOptions{IncludeBreakEvens: Bool(false)},
		})
		if err != nil {
			t.Fatalf("single err: %v", err)
		}
		view := batch.PnL[row.Offset : row.Offset+row.Length]
		j := 0
		for _, pt := range single.Points {
			// Filter to grid points
			inGrid := false
			for _, g := range batch.Grids[0] {
				if g == pt.Spot {
					inGrid = true
					break
				}
			}
			if inGrid {
				if view[j] != pt.PnL {
					t.Fatalf("row %d point %d mismatch: %v vs %v", i, j, view[j], pt.PnL)
				}
				j++
			}
		}
	}

	// Ragged grids & interning
	lc := strategies[2].Position
	ic := strategies[16].Position
	spots := []float64{320, 330, 340, 350, 360, 370, 380, 390}
	icPrep, _ := PreparePnLPosition(ic, market)
	msft := lc
	msft.ID = "MSFT"
	msftMarket := PnLMarketContext{Spot: 480, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}

	ragged, err := CalculatePnLCurves([]PnLBatchItem{
		{Position: &lc, Market: &market},
		{Position: &ic, Market: &market, Options: &PnLCurveOptions{Spots: spots}},
		{Prepared: icPrep, Options: &PnLCurveOptions{Spots: append([]float64{}, spots...)}},
		{Position: &msft, Market: &msftMarket},
	}, nil)
	if err != nil {
		t.Fatalf("ragged err: %v", err)
	}
	if ragged.PointsPerCurve != nil {
		t.Fatalf("expected nil PointsPerCurve on ragged batch")
	}
	if len(ragged.Grids) != 3 {
		t.Fatalf("expected 3 interned grids, got %d", len(ragged.Grids))
	}
	if ragged.Rows[1].GridIndex != ragged.Rows[2].GridIndex {
		t.Fatalf("expected identical spots to share gridIndex")
	}

	// Throw vs collect error mode
	late := PnLCurveOptions{PnLScenario: PnLScenario{EvaluationTimestamp: Int64(now + 20*testDayMs)}}
	leaps := strategies[14].Position
	empty := PnLPosition{}
	errItems := []PnLBatchItem{
		{Position: &leaps, Market: &market, Options: &late},
		{Position: &lc, Market: &market, Options: &late},
		{Position: &empty, Market: &market, Options: &PnLCurveOptions{PriceRange: &priceRange}},
		{Position: &empty, Market: &market},
	}
	if _, err := CalculatePnLCurves(errItems, &PnLBatchOptions{PnLCurveOptions: PnLCurveOptions{PriceRange: &priceRange}}); err == nil || !strings.HasPrefix(err.Error(), "Batch row 1: Evaluation after earliest expiration") {
		t.Fatalf("expected Batch row 1 error, got %v", err)
	}

	collected, err := CalculatePnLCurves(errItems, &PnLBatchOptions{OnError: BatchErrorCollect})
	if err != nil {
		t.Fatalf("collect mode should not fail: %v", err)
	}
	if collected.Rows[0].Error != "" {
		t.Fatalf("expected row 0 ok, got %v", collected.Rows[0].Error)
	}
	if !strings.HasPrefix(collected.Rows[1].Error, "Batch row 1: Evaluation after") || collected.Rows[1].PositionID != "LC" {
		t.Fatalf("unexpected row 1 failure: %+v", collected.Rows[1])
	}
	for _, v := range collected.PnL[collected.Rows[1].Offset : collected.Rows[1].Offset+collected.Rows[1].Length] {
		if !math.IsNaN(v) {
			t.Fatalf("expected NaN fill on failed row span, got %v", v)
		}
	}
	if collected.Rows[2].Length != 40 || !strings.Contains(collected.Rows[2].Error, "requires legs") {
		t.Fatalf("unexpected row 2 failure: %+v", collected.Rows[2])
	}
	if collected.Rows[3].GridIndex != -1 || collected.Rows[3].Length != 0 {
		t.Fatalf("expected row 3 gridIndex=-1 length=0, got %+v", collected.Rows[3])
	}
}
