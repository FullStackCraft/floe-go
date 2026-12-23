---
title: Getting Started
description: Install floe and start running options analytics in Go.
order: 1
---

## Installation

Install the module:

```bash
go get github.com/FullStackCraft/floe-go
```

## Quick Start

```go
package main

import (
  "fmt"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/blackscholes"
)

func main() {
  params := floe.BlackScholesParams{
    Spot:          100,
    Strike:        105,
    TimeToExpiry:  0.25,
    RiskFreeRate:  0.05,
    Volatility:    0.20,
    DividendYield: 0.01,
    OptionType:    floe.Call,
  }

  price := blackscholes.BlackScholes(params)
  greeks := blackscholes.CalculateGreeks(params)

  fmt.Printf("Price: %.2f\\n", price)
  fmt.Printf("Delta: %.5f\\n", greeks.Delta)
  fmt.Printf("Gamma: %.5f\\n", greeks.Gamma)
  fmt.Printf("Theta/day: %.5f\\n", greeks.Theta)
}
```

## Package Layout

`floe` is organized by focused Go packages:

1. `blackscholes` for pricing, Greeks, implied volatility, and time-to-expiry helpers.
2. `volatility` for IV surfaces and smile smoothing.
3. `exposure` for canonical/state-weighted/flow-delta dealer exposures.
4. `hedgeflow` for impulse curve, charm integral, and pressure cloud analysis.
5. `impliedpdf` for risk-neutral distribution estimation.
6. `iv` and `rv` for model-free IV vs realized volatility workflows.
7. `volresponse` for IV response z-score classification.
8. `pnl` for stock and multi-leg option profit and loss curves, exact expiration bounds, break-evens, packed batches, and 2D surfaces.
9. `metrics` for lognormal finishing probabilities, POP, EV, Kelly sizing, annualized returns, and Reg T / Cboe Rule 10.3 margin requirements.
10. `price` for lognormal, Gaussian, and Breeden-Litzenberger option-implied terminal price curves and expected-move intervals.

## Notes

- Time-sensitive APIs take explicit timestamps in milliseconds (`time.Now().UnixMilli()`).
- `blackscholes.CalculateImpliedVolatility` returns percent IV (for example `20` means `20%`).
- Most chain-based functions consume `floe.OptionChain` and `floe.NormalizedOption`.

## Next Steps

- Read the [API Reference](/documentation/api-reference)
- Explore [Recipes](/documentation/recipes)
- Run end-to-end patterns in [Examples](/examples)

## Calculate an Expiration Payoff

Supply entry premiums per unit, contract counts, and one reference timestamp. This illustrative AAPL trade uses a \$3 entry premium and the default 100-share multiplier:

```go
package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  now := time.Now().UnixMilli()
  expiration := now + 7*86_400_000

  curve, err := pnl.CalculatePnLCurve(
    pnl.PnLPosition{
      Symbol: "AAPL",
      Legs: []pnl.PnLLeg{
        {
          Type:                pnl.LegTypeOption,
          OptionType:          floe.Call,
          Strike:              355,
          ExpirationTimestamp: expiration,
          Quantity:            1,
          EntryPrice:          3,
        },
      },
    },
    pnl.PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04},
    &pnl.PnLCurveOptions{
      PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(expiration)},
    },
  )
  if err != nil {
    panic(err)
  }

  fmt.Println(curve.BreakEvens.Prices)          // [358]
  fmt.Println(curve.ExpirationStatistics.MaxLoss) // {finite 300}
}
```

Explore all 18 AAPL strategies, volatility models, and static diagrams in [Profit & Loss Analysis](/examples/profit-and-loss), or inspect probabilities, Kelly sizing, and Reg T / cash margin across those same strategies in [Trade Metrics & Margin](/examples/trade-metrics-and-margin).

## Overlay a Terminal Price Curve

Reuse the payoff's `Spots` coordinates so every density point aligns with strikes and curve samples:

```go
spots := make([]float64, len(curve.Points))
for i, p := range curve.Points {
  spots[i] = p.Spot
}
vol := 0.25
pc, err := price.CalculatePriceCurve(
  price.PriceMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04},
  price.PriceCurveOptions{
    EvaluationTimestamp: expiration,
    Volatility:          &vol,
    Spots:               spots,
  },
)
if err != nil {
  panic(err)
}
fmt.Println(pc.ExpectedMoves.OneSigma, pc.CoveredProbability)
```

Compare lognormal, Gaussian, and option-implied curves overlaid on expiration P&L in [Price Curves](/examples/price-curves).
