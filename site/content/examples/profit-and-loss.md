---
title: Profit & Loss Analysis
description: Calculate expiration payoffs, theoretical P&L curves, break-even prices, volatility scenarios, packed screener batches, and 2D surfaces in Go.
order: 8
---

The `pnl` package evaluates single-leg and multi-leg stock and option strategies across underlying price, time, and implied volatility with zero external dependencies. Below are runnable Go examples using the canonical AAPL \$354.00 dataset (`2026-11-30 21:00 UTC`), followed by static payoff diagrams and Go snippets for all 18 Option Screener strategies.

## Single-Leg Valuation Today vs Expiration

Evaluate a 7-day AAPL \$355 long call after a 3% rally (\$365) both today (with fixed-IV Greeks and leg breakdown) and at expiration (with exact break-even and global bounds):

```go
package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  const dayMs int64 = 86_400_000
  asOf := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
  expiry := asOf + 7*dayMs

  market := pnl.PnLMarketContext{
    Spot:          354,
    AsOfTimestamp: asOf,
    RiskFreeRate:  0.04,
    DividendYield: 0.004,
  }
  longCall := pnl.PnLPosition{
    ID:     "LC",
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {
        Type:                pnl.LegTypeOption,
        OptionType:          floe.Call,
        Strike:              355,
        ExpirationTimestamp: expiry,
        Quantity:            1,
        ImpliedVolatility:   pnl.Float64(0.25),
        EntryPrice:          4.5258,
      },
    },
  }

  prepared, _ := pnl.PreparePnLPosition(longCall, market)
  rally := 365.0

  today, _ := pnl.CalculatePnL(longCall, market, &pnl.PnLPointOptions{
    PnLScenario:      pnl.PnLScenario{Spot: pnl.Float64(rally)},
    PnLOutputOptions: pnl.PnLOutputOptions{IncludeLegBreakdown: true, IncludeGreeks: true},
  })
  fmt.Printf("Now at $%.0f: P&L $%.2f · value $%.2f · cost $%.2f\n",
    rally, today.PnL, today.PositionValue, today.TotalEntryCost)
  fmt.Printf("Greeks: delta=%.2f gamma=%.2f theta=%.2f/day vega=%.2f\n",
    today.Greeks.Delta, today.Greeks.Gamma, today.Greeks.Theta, today.Greeks.Vega)

  atExpiry, _ := prepared.CalculatePoint(&pnl.PnLPointOptions{
    PnLScenario: pnl.PnLScenario{Spot: pnl.Float64(rally), EvaluationTimestamp: pnl.Int64(expiry)},
  })
  curve, _ := prepared.CalculateCurve(&pnl.PnLCurveOptions{
    PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(expiry)},
  })
  fmt.Printf("At expiration at $%.0f: P&L $%.2f\n", rally, atExpiry.PnL)
  fmt.Printf("Break-even: $%.2f · Max profit: %s · Max loss: $%.2f\n",
    curve.BreakEvens.Prices[0],
    curve.ExpirationStatistics.MaxProfit.Kind,
    curve.ExpirationStatistics.MaxLoss.Amount)
}
```

**Output:**

```text
Now at $365: P&L $715.77 · value $1168.35 · cost $452.58
Greeks: delta=79.94 gamma=2.22 theta=-28.06/day vega=14.17
At expiration at $365: P&L $547.42
Break-even: $359.53 · Max profit: unlimited · Max loss: $452.58
```

## Multi-Leg Iron Condor & Calendar Spread

Same-expiration strategies yield exact closed-form break-evens and risk regions (`analytic`), while multi-expiration calendars evaluate at the front expiration (`frontExpiration`) and refine roots numerically:

```go
// 7-day AAPL 335/345/365/375 Iron Condor (net entry credit -$233.37)
condorExpiry, _ := condor.CalculateCurve(&pnl.PnLCurveOptions{
  PnLScenario: pnl.PnLScenario{EvaluationTimestamp: condor.EarliestExpiration},
})
fmt.Printf("Iron condor break-evens: %.2f (%s)\n",
  condorExpiry.BreakEvens.Prices, condorExpiry.BreakEvens.Method)
fmt.Printf("Max profit: $%.2f · Max loss: $%.2f\n",
  condorExpiry.ExpirationStatistics.MaxProfit.Amount,
  condorExpiry.ExpirationStatistics.MaxLoss.Amount)

// 7d / 30d AAPL 355 Long Call Calendar (net entry debit $642.34)
calFront, _ := calendar.CalculateCurve(&pnl.PnLCurveOptions{
  PnLScenario: pnl.PnLScenario{EvaluationTimestamp: calendar.EarliestExpiration},
})
fmt.Printf("Calendar front break-evens: %.2f (%s, complete=%v)\n",
  calFront.BreakEvens.Prices, calFront.BreakEvens.Method, calFront.BreakEvens.Complete)
```

**Output:**

```text
Iron condor break-evens: [342.67 367.33] (analytic)
Max profit: $233.37 · Max loss: $766.63
Calendar front break-evens: [347.29 363.88] (numerical, complete=false)
```

## Batch Screening — 100 Strategy Curves

`pnl.CalculatePnLCurves` evaluates hundreds or thousands of screener rows into one contiguous `[]float64` buffer while deduplicating shared price grids:

```go
priceRange := pnl.PnLPriceRange{Min: 301, Max: 407, Points: 50}
start := time.Now()
batch, err := pnl.CalculatePnLCurves(items, &pnl.PnLBatchOptions{
  PnLCurveOptions: pnl.PnLCurveOptions{
    PriceRange:       &priceRange,
    PnLOutputOptions: pnl.PnLOutputOptions{IncludeBreakEvens: pnl.Bool(false), IncludeStatistics: pnl.Bool(false)},
  },
})
if err != nil {
  panic(err)
}
elapsed := time.Since(start)
fmt.Printf("%d rows · %d values in one []float64 (%s) · %d shared grid\n",
  len(batch.Rows), len(batch.PnL), elapsed, len(batch.Grids))
```

To score those same 18 AAPL strategies by probability of profit, expected value, Kelly fraction, annualized return on margin, and Cboe Rule 10.3 / Regulation T margin requirements, see [Trade Metrics & Margin](/examples/trade-metrics-and-margin).
