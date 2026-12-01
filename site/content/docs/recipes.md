---
title: Recipes
description: Practical Go workflows combining floe packages.
order: 3
---

## Build IV Surfaces and Dealer Exposures

```go
package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/exposure"
  "github.com/FullStackCraft/floe-go/volatility"
)

func main() {
  now := time.Now().UnixMilli()

  chain := floe.OptionChain{
    Symbol:        "SPY",
    Spot:          450.5,
    RiskFreeRate:  0.05,
    DividendYield: 0.01,
    Options:       loadOptions(),
  }

  surfaces := volatility.GetIVSurfaces(floe.SmoothingTotalVariance, chain, now)
  variants := exposure.CalculateGammaVannaCharmExposures(
    chain,
    surfaces,
    floe.ExposureCalculationOptions{AsOfTimestamp: now},
  )

  for _, exp := range variants {
    fmt.Printf("Exp %d | Canonical Net %.0f | Max Gamma K %.0f\\n", exp.Expiration, exp.Canonical.TotalNetExposure, exp.Canonical.StrikeOfMaxGamma)
  }
}

func loadOptions() []floe.NormalizedOption {
  return []floe.NormalizedOption{}
}
```

## Use Market Price -> IV -> Greeks

```go
package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/blackscholes"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := time.Now().Add(30 * 24 * time.Hour).UnixMilli()

  tte := blackscholes.GetTimeToExpirationInYears(expiry, now)

  ivPercent := blackscholes.CalculateImpliedVolatility(
    2.50,  // market option price
    100.0, // spot
    105.0, // strike
    0.05,
    0.01,
    tte,
    floe.Call,
  )

  greeks := blackscholes.CalculateGreeks(floe.BlackScholesParams{
    Spot:          100,
    Strike:        105,
    TimeToExpiry:  tte,
    RiskFreeRate:  0.05,
    DividendYield: 0.01,
    Volatility:    ivPercent / 100.0,
    OptionType:    floe.Call,
  })

  fmt.Printf("IV: %.2f%%\\n", ivPercent)
  fmt.Printf("Price: %.2f | Delta: %.5f | Vega: %.5f\\n", greeks.Price, greeks.Delta, greeks.Vega)
}
```

## Run Combined Hedge Flow Analysis

```go
analysis := hedgeflow.AnalyzeHedgeFlow(
  canonicalExposure,
  callSurface,
  hedgeflow.HedgeImpulseConfig{},
  hedgeflow.CharmIntegralConfig{},
  time.Now().UnixMilli(),
)

fmt.Println(analysis.ImpulseCurve.Regime)
fmt.Println(analysis.CharmIntegral.Direction)
fmt.Println(analysis.RegimeParams.Regime)
```

## Price an AAPL Calendar at Its Front Expiration

The short call expires in seven days while the long call still has 23 days of time value remaining. `pnl.PreparePnLPosition` prices both legs consistently at the front expiration and computes stress envelopes across volatility shifts:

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
  now := time.Now().UnixMilli()
  market := pnl.PnLMarketContext{AsOfTimestamp: now, Spot: 354, RiskFreeRate: 0.04}

  spread, err := pnl.PreparePnLPosition(pnl.PnLPosition{
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {
        Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 355,
        Quantity: -1, EntryPrice: 4, ImpliedVolatility: pnl.Float64(0.25),
        ExpirationTimestamp: now + 7*dayMs,
      },
      {
        Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 355,
        Quantity: 1, EntryPrice: 9, ImpliedVolatility: pnl.Float64(0.25),
        ExpirationTimestamp: now + 30*dayMs,
      },
    },
  }, market)
  if err != nil {
    panic(err)
  }

  front, _ := spread.CalculateCurve(&pnl.PnLCurveOptions{
    PnLScenario: pnl.PnLScenario{EvaluationTimestamp: spread.EarliestExpiration},
  })
  fmt.Println("Front break-evens:", front.BreakEvens.Prices)
  fmt.Printf("Sampled range: %.2f to %.2f\n", front.SampledStatistics.MinPnL, front.SampledStatistics.MaxPnL)

  envelope, _ := spread.CalculateEnvelope(
    &pnl.PnLCurveOptions{Spots: []float64{340, 350, 360, 370}},
    []pnl.PnLScenario{{VolatilityShift: -0.05}, {VolatilityShift: 0}, {VolatilityShift: 0.05}},
  )
  fmt.Println("Min P&L:", envelope.MinPnL)
  fmt.Println("Max P&L:", envelope.MaxPnL)
}
```

## Concurrent High-Throughput Strategy Screening

`*pnl.PreparedPnLPosition` is immutable and safe to share across goroutines, making it straightforward to fan out scenario surfaces or large screener batches across CPU cores:

```go
package main

import (
  "fmt"
  "sync"

  "github.com/FullStackCraft/floe-go/pnl"
)

func evaluateStressGrid(prepared []*pnl.PreparedPnLPosition, shifts []float64) {
  var wg sync.WaitGroup
  priceRange := pnl.PnLPriceRange{Min: 300, Max: 410, Points: 50}

  for _, shift := range shifts {
    wg.Add(1)
    go func(volShift float64) {
      defer wg.Done()
      items := make([]pnl.PnLBatchItem, len(prepared))
      for i, p := range prepared {
        items[i] = pnl.PnLBatchItem{Prepared: p}
      }
      batch, err := pnl.CalculatePnLCurves(items, &pnl.PnLBatchOptions{
        OnError: pnl.BatchErrorCollect,
        PnLCurveOptions: pnl.PnLCurveOptions{
          PnLScenario:      pnl.PnLScenario{VolatilityShift: volShift},
          PnLOutputOptions: pnl.PnLOutputOptions{IncludeBreakEvens: pnl.Bool(false), IncludeStatistics: pnl.Bool(false)},
          PriceRange:       &priceRange,
        },
      })
      if err == nil {
        fmt.Printf("Shift %+.2f: %d curves packed into %d floats\n", volShift, len(batch.Rows), len(batch.PnL))
      }
    }(shift)
  }
  wg.Wait()
}
```
