"use client";

import Link from "next/link";
import { useState } from "react";

const EXAMPLES = {
  "black-scholes": {
    title: "Black-Scholes Pricing",
    description: "Price calls and puts with the Go Black-Scholes package.",
    code: `package main

import (
  "fmt"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/blackscholes"
)

func main() {
  params := floe.BlackScholesParams{
    Spot:         100,
    Strike:       105,
    TimeToExpiry: 0.25,
    RiskFreeRate: 0.05,
    Volatility:   0.20,
    OptionType:   floe.Call,
  }

  callPrice := blackscholes.BlackScholes(params)
  putPrice := blackscholes.BlackScholes(floe.BlackScholesParams{
    Spot:         params.Spot,
    Strike:       params.Strike,
    TimeToExpiry: params.TimeToExpiry,
    RiskFreeRate: params.RiskFreeRate,
    Volatility:   params.Volatility,
    OptionType:   floe.Put,
  })

  fmt.Printf("Call: %.2f\\n", callPrice)
  fmt.Printf("Put: %.2f\\n", putPrice)
}`,
  },
  greeks: {
    title: "Greeks",
    description: "Compute first, second, and third order Greeks.",
    code: `package main

import (
  "fmt"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/blackscholes"
)

func main() {
  greeks := blackscholes.CalculateGreeks(floe.BlackScholesParams{
    Spot:          100,
    Strike:        105,
    TimeToExpiry:  0.25,
    RiskFreeRate:  0.05,
    Volatility:    0.20,
    DividendYield: 0.01,
    OptionType:    floe.Call,
  })

  fmt.Printf("Price: %.2f\\n", greeks.Price)
  fmt.Printf("Delta: %.5f\\n", greeks.Delta)
  fmt.Printf("Gamma: %.5f\\n", greeks.Gamma)
  fmt.Printf("Theta/day: %.5f\\n", greeks.Theta)
  fmt.Printf("Vanna: %.5f\\n", greeks.Vanna)
  fmt.Printf("Charm/day: %.5f\\n", greeks.Charm)
}`,
  },
  "iv-surfaces": {
    title: "IV Surfaces",
    description: "Build smoothed IV surfaces for calls and puts.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/volatility"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := time.Now().Add(30 * 24 * time.Hour).UnixMilli()

  options := []floe.NormalizedOption{
    {Strike: 95, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 7.1, Ask: 7.3, Mark: 7.2, ImpliedVolatility: 0.22},
    {Strike: 100, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 4.8, Ask: 5.0, Mark: 4.9, ImpliedVolatility: 0.20},
    {Strike: 105, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 3.0, Ask: 3.2, Mark: 3.1, ImpliedVolatility: 0.19},
    {Strike: 95, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 1.0, Ask: 1.2, Mark: 1.1, ImpliedVolatility: 0.24},
    {Strike: 100, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 2.7, Ask: 2.9, Mark: 2.8, ImpliedVolatility: 0.21},
    {Strike: 105, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 5.6, Ask: 5.8, Mark: 5.7, ImpliedVolatility: 0.20},
  }

  chain := floe.OptionChain{
    Symbol:        "SPY",
    Spot:          100,
    RiskFreeRate:  0.05,
    DividendYield: 0.01,
    Options:       options,
  }

  surfaces := volatility.GetIVSurfaces(floe.SmoothingTotalVariance, chain, now)
  fmt.Printf("Built %d surfaces\\n", len(surfaces))
}`,
  },
  "dealer-exposures": {
    title: "Dealer Exposures",
    description: "Calculate canonical, state-weighted, and flow-delta exposures.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/exposure"
  "github.com/FullStackCraft/floe-go/volatility"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := time.Now().Add(7 * 24 * time.Hour).UnixMilli()

  options := []floe.NormalizedOption{
    {Strike: 440, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 13.1, Ask: 13.3, Mark: 13.2, OpenInterest: 21000, ImpliedVolatility: 0.19},
    {Strike: 440, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 2.8, Ask: 3.0, Mark: 2.9, OpenInterest: 18000, ImpliedVolatility: 0.20},
    {Strike: 445, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 9.0, Ask: 9.2, Mark: 9.1, OpenInterest: 28000, ImpliedVolatility: 0.18},
    {Strike: 445, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 4.9, Ask: 5.1, Mark: 5.0, OpenInterest: 25000, ImpliedVolatility: 0.19},
    {Strike: 450, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 5.7, Ask: 5.9, Mark: 5.8, OpenInterest: 36000, ImpliedVolatility: 0.17},
    {Strike: 450, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 8.3, Ask: 8.5, Mark: 8.4, OpenInterest: 34000, ImpliedVolatility: 0.18},
  }

  chain := floe.OptionChain{Symbol: "SPY", Spot: 447.5, RiskFreeRate: 0.05, DividendYield: 0.01, Options: options}
  surfaces := volatility.GetIVSurfaces(floe.SmoothingTotalVariance, chain, now)
  variants := exposure.CalculateGammaVannaCharmExposures(chain, surfaces, floe.ExposureCalculationOptions{AsOfTimestamp: now})

  for _, exp := range variants {
    fmt.Printf("Expiry %d | Canonical Net: %.0f | StateWeighted Net: %.0f\\n", exp.Expiration, exp.Canonical.TotalNetExposure, exp.StateWeighted.TotalNetExposure)
  }
}`,
  },
  "implied-pdf": {
    title: "Implied PDF",
    description: "Estimate risk-neutral distribution and pull range probabilities.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/impliedpdf"
)

func main() {
  expiry := time.Now().Add(14 * 24 * time.Hour).UnixMilli()
  calls := []floe.NormalizedOption{
    {Strike: 490, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 15.2, Ask: 15.5},
    {Strike: 495, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 11.4, Ask: 11.7},
    {Strike: 500, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 8.1, Ask: 8.4},
    {Strike: 505, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 5.3, Ask: 5.6},
    {Strike: 510, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 3.1, Ask: 3.4},
  }

  result := impliedpdf.EstimateImpliedProbabilityDistribution("QQQ", 502.5, calls, time.Now().UnixMilli())
  if !result.Success {
    panic(result.Error)
  }

  dist := *result.Distribution
  rangeProb := impliedpdf.GetProbabilityInRange(dist, 495, 510)
  p90 := impliedpdf.GetQuantile(dist, 0.90)

  fmt.Printf("Mode: %.0f\\n", dist.MostLikelyPrice)
  fmt.Printf("Expected Move: %.2f\\n", dist.ExpectedMove)
  fmt.Printf("P(495-510): %.2f%%\\n", rangeProb*100)
  fmt.Printf("90th percentile: %.0f\\n", p90)
}`,
  },
  "iv-vs-rv": {
    title: "IV vs RV",
    description: "Compare model-free implied vol with realized vol and vol-response z-score.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/iv"
  "github.com/FullStackCraft/floe-go/rv"
  "github.com/FullStackCraft/floe-go/volresponse"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := time.Now().Add(6 * time.Hour).UnixMilli()

  options := []floe.NormalizedOption{
    {Strike: 595, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 5.2, Ask: 5.4},
    {Strike: 595, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 0.5, Ask: 0.7},
    {Strike: 600, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 2.1, Ask: 2.3},
    {Strike: 600, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 2.0, Ask: 2.2},
    {Strike: 605, ExpirationTimestamp: expiry, OptionType: floe.Call, Bid: 0.7, Ask: 0.9},
    {Strike: 605, ExpirationTimestamp: expiry, OptionType: floe.Put, Bid: 5.3, Ask: 5.5},
  }

  ivResult := iv.ComputeVarianceSwapIV(options, 600, 0.05, now)

  ticks := []rv.PriceObservation{
    {Price: 600.0, Timestamp: float64(now - 300000)},
    {Price: 600.6, Timestamp: float64(now - 240000)},
    {Price: 599.8, Timestamp: float64(now - 180000)},
    {Price: 600.9, Timestamp: float64(now - 120000)},
    {Price: 601.2, Timestamp: float64(now - 60000)},
    {Price: 600.7, Timestamp: float64(now)},
  }
  rvResult := rv.ComputeRealizedVolatility(ticks)

  obs := make([]volresponse.VolResponseObservation, 0)
  obs = append(obs, volresponse.BuildVolResponseObservation(0.22, 0.19, 600.8, now-2000, 0.20, 600.1))
  obs = append(obs, volresponse.BuildVolResponseObservation(0.23, 0.20, 601.1, now-1000, 0.22, 600.8))
  obs = append(obs, volresponse.BuildVolResponseObservation(0.24, 0.21, 601.4, now, 0.23, 601.1))

  // For production use, feed 30+ observations.
  z := volresponse.ComputeVolResponseZScore(obs, volresponse.VolResponseConfig{MinObservations: 3})

  fmt.Printf("IV: %.2f%% | RV: %.2f%% | Spread: %.2f pts\\n", ivResult.ImpliedVolatility*100, rvResult.RealizedVolatility*100, (ivResult.ImpliedVolatility-rvResult.RealizedVolatility)*100)
  fmt.Printf("Vol response signal: %s (z=%.2f)\\n", z.Signal, z.ZScore)
}`,
  },
  "pnl-basic": {
    title: "Basic P&L",
    description: "Value a long call today (with Greeks) and at expiration (with exact break-even and bounds).",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := now + 7*86_400_000

  market := pnl.PnLMarketContext{
    Spot:          354,
    AsOfTimestamp: now,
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
        EntryPrice:          4.53,
      },
    },
  }

  prepared, err := pnl.PreparePnLPosition(longCall, market)
  if err != nil {
    panic(err)
  }

  today, _ := prepared.CalculatePoint(&pnl.PnLPointOptions{
    PnLScenario:      pnl.PnLScenario{Spot: pnl.Float64(365)},
    PnLOutputOptions: pnl.PnLOutputOptions{IncludeGreeks: true},
  })
  curve, _ := prepared.CalculateCurve(&pnl.PnLCurveOptions{
    PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(expiry)},
  })

  fmt.Printf("Today at $365: P&L $%.2f | Delta %.2f\\n", today.PnL, today.Greeks.Delta)
  fmt.Printf("Break-evens: %v | Max loss: $%.2f\\n", curve.BreakEvens.Prices, curve.ExpirationStatistics.MaxLoss.Amount)
}`,
  },
  "pnl-multi": {
    title: "Multi-Leg P&L",
    description: "Analyze an AAPL iron condor's exact bounds and a calendar spread at its front expiration.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  const dayMs int64 = 86_400_000
  now := time.Now().UnixMilli()
  exp7 := now + 7*dayMs
  exp30 := now + 30*dayMs

  market := pnl.PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}

  condor := pnl.PnLPosition{
    ID:     "IC",
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 335, ExpirationTimestamp: exp7, Quantity: 1, EntryPrice: 0.90, ImpliedVolatility: pnl.Float64(0.272)},
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 345, ExpirationTimestamp: exp7, Quantity: -1, EntryPrice: 2.13, ImpliedVolatility: pnl.Float64(0.260)},
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 365, ExpirationTimestamp: exp7, Quantity: -1, EntryPrice: 1.54, ImpliedVolatility: pnl.Float64(0.243)},
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 375, ExpirationTimestamp: exp7, Quantity: 1, EntryPrice: 0.44, ImpliedVolatility: pnl.Float64(0.238)},
    },
  }
  icCurve, _ := pnl.CalculatePnLCurve(condor, market, &pnl.PnLCurveOptions{
    PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(exp7)},
  })
  fmt.Printf("Condor break-evens: %.2f | Max profit: $%.2f | Max loss: $%.2f\\n",
    icCurve.BreakEvens.Prices,
    icCurve.ExpirationStatistics.MaxProfit.Amount,
    icCurve.ExpirationStatistics.MaxLoss.Amount)

  calendar := pnl.PnLPosition{
    ID:     "LCCS",
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 355, ExpirationTimestamp: exp7, Quantity: -1, EntryPrice: 4.53, ImpliedVolatility: pnl.Float64(0.25)},
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 355, ExpirationTimestamp: exp30, Quantity: 1, EntryPrice: 10.95, ImpliedVolatility: pnl.Float64(0.27)},
    },
  }
  calCurve, _ := pnl.CalculatePnLCurve(calendar, market, &pnl.PnLCurveOptions{
    PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(exp7)},
  })
  fmt.Printf("Calendar front break-evens: %.2f (method=%s)\\n", calCurve.BreakEvens.Prices, calCurve.BreakEvens.Method)
}`,
  },
  "pnl-batch": {
    title: "Batch P&L",
    description: "Evaluate 100 option screener curves into a single packed []float64 slice.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  now := time.Now().UnixMilli()
  expiry := now + 7*86_400_000
  market := pnl.PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04}

  items := make([]pnl.PnLBatchItem, 100)
  for i := 0; i < 100; i++ {
    strike := 330.0 + float64(i%10)*5.0
    pos := pnl.PnLPosition{
      ID: fmt.Sprintf("CALL-%d", i),
      Legs: []pnl.PnLLeg{
        {
          Type:                pnl.LegTypeOption,
          OptionType:          floe.Call,
          Strike:              strike,
          ExpirationTimestamp: expiry,
          Quantity:            1,
          EntryPrice:          4.50,
          ImpliedVolatility:   pnl.Float64(0.25),
        },
      },
    }
    prep, _ := pnl.PreparePnLPosition(pos, market)
    items[i] = pnl.PnLBatchItem{Prepared: prep}
  }

  start := time.Now()
  batch, err := pnl.CalculatePnLCurves(items, &pnl.PnLBatchOptions{
    PnLCurveOptions: pnl.PnLCurveOptions{
      PriceRange:       &pnl.PnLPriceRange{Min: 300, Max: 410, Points: 50},
      PnLOutputOptions: pnl.PnLOutputOptions{IncludeBreakEvens: pnl.Bool(false), IncludeStatistics: pnl.Bool(false)},
    },
  })
  if err != nil {
    panic(err)
  }
  fmt.Printf("%d curves (%d values, %d shared grid) in %s\\n",
    len(batch.Rows), len(batch.PnL), len(batch.Grids), time.Since(start))
}`,
  },
  "trade-metrics": {
    title: "Trade Metrics",
    description: "Compute lognormal finishing probabilities, POP, EV, reward-to-risk, Kelly fraction, and annualized returns.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/metrics"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
  exp := now + 7*86_400_000

  dist := metrics.LognormalPriceParams{
    Spot:          354,
    Volatility:    0.25,
    TimeToExpiry:  7.0 / 365.0,
    RiskFreeRate:  0.04,
    DividendYield: 0.004,
  }
  pBelow, _ := metrics.ProbabilityOfFinishingBelow(343, dist)
  pBetween, _ := metrics.ProbabilityOfFinishingBetween(343, 365, dist)
  pAbove, _ := metrics.ProbabilityOfFinishingAbove(365, dist)
  fmt.Printf("7d bands: <$343 %.1f%% | $343-$365 %.1f%% | >$365 %.1f%%\\n",
    pBelow*100, pBetween*100, pAbove*100)

  market := pnl.PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}
  ironCondor := pnl.PnLPosition{
    ID:     "IC",
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 335, ExpirationTimestamp: exp, Quantity: 1, EntryPrice: 0.90, ImpliedVolatility: pnl.Float64(0.272)},
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 345, ExpirationTimestamp: exp, Quantity: -1, EntryPrice: 2.13, ImpliedVolatility: pnl.Float64(0.260)},
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 365, ExpirationTimestamp: exp, Quantity: -1, EntryPrice: 1.54, ImpliedVolatility: pnl.Float64(0.243)},
      {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 375, ExpirationTimestamp: exp, Quantity: 1, EntryPrice: 0.44, ImpliedVolatility: pnl.Float64(0.238)},
    },
  }

  m, err := metrics.CalculatePositionMetrics(ironCondor, market, nil)
  if err != nil {
    panic(err)
  }
  rr, _ := metrics.RewardToRiskRatio(m.MaxProfit.Amount, m.MaxLoss.Amount)
  kelly, _ := metrics.KellyFraction(*m.ProbabilityOfProfit, *m.AverageProfit/(*m.AverageLoss))
  simpleAnn, _ := metrics.AnnualizedReturn(m.MaxProfit.Amount/m.MaxLoss.Amount, *m.DaysToExpiration, nil)
  compoundAnn, _ := metrics.AnnualizedReturn(m.MaxProfit.Amount/m.MaxLoss.Amount, *m.DaysToExpiration, &metrics.AnnualizedReturnOptions{
    Compounding: metrics.CompoundingCompound,
  })

  fmt.Printf("IC POP: %.1f%% | EV: $%.2f | R:R: %.2fx | Kelly: %.2f%%\\n",
    *m.ProbabilityOfProfit*100, *m.ExpectedValue, rr, kelly*100)
  fmt.Printf("Max ROM simple: %.1f%% | compound: %.0f%%\\n", simpleAnn*100, compoundAnn*100)
}`,
  },
  "margin-requirements": {
    title: "Margin Requirements",
    description: "Calculate Cboe Rule 10.3 / Regulation T initial margin across margin and cash accounts.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/metrics"
  "github.com/FullStackCraft/floe-go/pnl"
)

func main() {
  now := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()
  exp := now + 7*86_400_000
  market := pnl.PnLMarketContext{Spot: 354, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}

  csp := pnl.PnLPosition{
    ID:     "CSP",
    Symbol: "AAPL",
    Legs: []pnl.PnLLeg{
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 350, ExpirationTimestamp: exp, Quantity: -1, EntryPrice: 3.122},
    },
  }

  for _, acct := range []metrics.MarginAccount{metrics.AccountMargin, metrics.AccountCash} {
    req, err := metrics.CalculateMarginRequirement(csp, market, &metrics.MarginOptions{Account: acct})
    if err != nil {
      panic(err)
    }
    if req.Permitted {
      fmt.Printf("CSP (%s): initial=$%.2f shortProceeds=$%.2f applied=$%.2f net=$%.2f\\n",
        acct, *req.InitialRequirement, req.ShortProceeds, req.ProceedsApplied, *req.NetRequirement)
    } else {
      fmt.Printf("CSP (%s): not permitted (%s)\\n", acct, req.Reason)
    }
  }

  eurSpread := pnl.PnLPosition{
    ID:     "EUR_PCS",
    Symbol: "SPX",
    Legs: []pnl.PnLLeg{
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 350, ExpirationTimestamp: exp, Quantity: -1, EntryPrice: 4.50},
      {Type: pnl.LegTypeOption, OptionType: floe.Put, Strike: 340, ExpirationTimestamp: exp, Quantity: 1, EntryPrice: 2.10},
    },
  }
  eurCash, _ := metrics.CalculateMarginRequirement(eurSpread, market, &metrics.MarginOptions{
    Account:         metrics.AccountCash,
    BroadBasedIndex: true,
    ExerciseStyle:   metrics.ExerciseEuropean,
  })
  fmt.Printf("European cash-settled spread (cash): permitted=%v net=$%.2f\\n",
    eurCash.Permitted, *eurCash.NetRequirement)
}`,
  },
  "price-curves": {
    title: "Price Curves",
    description: "Compare lognormal, Gaussian, and Breeden-Litzenberger option-implied terminal densities overlaid on P&L coordinates.",
    code: `package main

import (
  "fmt"
  "time"

  floe "github.com/FullStackCraft/floe-go"
  "github.com/FullStackCraft/floe-go/blackscholes"
  "github.com/FullStackCraft/floe-go/pnl"
  "github.com/FullStackCraft/floe-go/price"
)

func main() {
  now := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).UnixMilli()
  evalTS := now + 30*86_400_000
  market := price.PriceMarketContext{Spot: 200, AsOfTimestamp: now, RiskFreeRate: 0.04, DividendYield: 0.004}

  // Reuse exact P&L coordinates for an aligned overlay.
  pnlCurve, _ := pnl.CalculatePnLCurve(
    pnl.PnLPosition{
      ID: "LC",
      Legs: []pnl.PnLLeg{
        {Type: pnl.LegTypeOption, OptionType: floe.Call, Strike: 200, ExpirationTimestamp: evalTS, Quantity: 1, EntryPrice: 6.0},
      },
    },
    market,
    &pnl.PnLCurveOptions{
      PnLScenario: pnl.PnLScenario{EvaluationTimestamp: pnl.Int64(evalTS)},
      PriceRange:  &pnl.PnLPriceRange{Min: 150, Max: 250, Points: 50},
    },
  )
  spots := make([]float64, len(pnlCurve.Points))
  for i, p := range pnlCurve.Points {
    spots[i] = p.Spot
  }

  vol := 0.25
  ln, _ := price.CalculatePriceCurve(market, price.PriceCurveOptions{
    EvaluationTimestamp: evalTS,
    Volatility:          &vol,
    Spots:               spots,
  })
  gs, _ := price.CalculatePriceCurve(market, price.PriceCurveOptions{
    EvaluationTimestamp: evalTS,
    Volatility:          &vol,
    Model:               &price.PriceModel{Kind: price.ModelGaussian},
    Spots:               spots,
  })

  calls := make([]floe.NormalizedOption, 0, 21)
  for k := 150.0; k <= 250.0; k += 5.0 {
    mid := blackscholes.BlackScholes(floe.BlackScholesParams{
      Spot: 200, Strike: k, TimeToExpiry: 30.0 / 365.0, Volatility: vol,
      RiskFreeRate: 0.04, DividendYield: 0.004, OptionType: floe.Call,
    })
    calls = append(calls, floe.NormalizedOption{
      Strike: k, OptionType: floe.Call, Underlying: "AAPL",
      ExpirationTimestamp: evalTS, Bid: mid, Ask: mid, Mark: mid,
    })
  }
  imp, _ := price.CalculatePriceCurve(market, price.PriceCurveOptions{
    EvaluationTimestamp: evalTS,
    Model:               &price.PriceModel{Kind: price.ModelImplied, CallOptions: calls},
    Spots:               spots,
  })

  fmt.Printf("Lognormal 1s: [%.2f, %.2f] covered=%.2f%%\\n", ln.ExpectedMoves.OneSigma.Lower, ln.ExpectedMoves.OneSigma.Upper, ln.CoveredProbability*100)
  fmt.Printf("Gaussian  1s: [%.2f, %.2f] SD=%.2f\\n", gs.ExpectedMoves.OneSigma.Lower, gs.ExpectedMoves.OneSigma.Upper, gs.StandardDeviation)
  fmt.Printf("Implied   1s: [%.2f, %.2f] rawMass=%.4f clipped=%d\\n", imp.ExpectedMoves.OneSigma.Lower, imp.ExpectedMoves.OneSigma.Upper, imp.Diagnostics.RawMass, imp.Diagnostics.ClippedStrikes)
}`,
  },
} as const;

type ExampleKey = keyof typeof EXAMPLES;

export default function PlaygroundPage() {
  const [activeExample, setActiveExample] = useState<ExampleKey>("black-scholes");
  const [copied, setCopied] = useState(false);

  const example = EXAMPLES[activeExample];

  const handleCopy = async () => {
    await navigator.clipboard.writeText(example.code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <main className="min-h-screen bg-gray-50">
      <header className="bg-white border-b border-gray-200">
        <div className="max-w-7xl mx-auto px-4 py-4 flex items-center justify-between">
          <div className="flex items-center gap-6">
            <Link href="/" className="font-mono text-2xl font-bold text-[#00ADD8]">
              floe
            </Link>
            <span className="text-gray-300">|</span>
            <h1 className="text-lg font-medium">Playground</h1>
          </div>
          <nav className="flex gap-4">
            <Link href="/documentation" className="text-gray-600 hover:text-black transition-colors">
              Docs
            </Link>
            <Link href="/examples" className="text-gray-600 hover:text-black transition-colors">
              Examples
            </Link>
          </nav>
        </div>
      </header>

      <div className="max-w-7xl mx-auto px-4 py-8">
        <div className="mb-6">
          <div className="flex flex-wrap gap-2">
            {(Object.keys(EXAMPLES) as ExampleKey[]).map((key) => (
              <button
                key={key}
                onClick={() => setActiveExample(key)}
                className={`px-4 py-2 rounded-lg font-medium transition-colors ${
                  activeExample === key
                    ? "bg-[#00ADD8] text-white"
                    : "bg-white border border-gray-200 text-gray-700 hover:border-gray-400"
                }`}
              >
                {EXAMPLES[key].title}
              </button>
            ))}
          </div>
          <p className="mt-3 text-gray-600">{example.description}</p>
        </div>

        <div className="rounded-lg overflow-hidden border border-gray-200 shadow-sm bg-[#0b1720]">
          <div className="flex items-center justify-between px-4 py-3 border-b border-[#1d3645] bg-[#122331]">
            <span className="font-mono text-xs text-[#9ecde0]">main.go</span>
            <button
              onClick={handleCopy}
              className="text-xs px-2 py-1 rounded bg-[#00ADD8] text-white hover:bg-[#0087AB] transition-colors cursor-pointer"
            >
              {copied ? "Copied" : "Copy"}
            </button>
          </div>
          <pre className="p-5 overflow-x-auto text-sm leading-6 text-[#d7e7ef]">
            <code>{example.code}</code>
          </pre>
        </div>

        <div className="mt-8 bg-white rounded-lg border border-gray-200 p-6">
          <h2 className="font-mono text-lg font-semibold mb-3">Tips</h2>
          <ul className="text-gray-600 space-y-2 text-sm">
            <li>• These snippets are designed for server-side Go workflows</li>
            <li>
              • Import from <code className="bg-gray-100 px-1 rounded">github.com/FullStackCraft/floe-go</code> and package submodules
            </li>
            <li>
              • Check the <Link href="/documentation" className="text-[#00ADD8] hover:underline">documentation</Link> for package-level API details
            </li>
            <li>• Pass explicit timestamps (for example <code className="bg-gray-100 px-1 rounded">time.Now().UnixMilli()</code>) where required</li>
          </ul>
        </div>
      </div>
    </main>
  );
}
