---
title: Trade Metrics & Margin
description: Compute lognormal finishing probabilities, POP, expected value, Kelly fractions, annualized returns, and Cboe Rule 10.3 / Regulation T margin requirements in Go.
order: 9
---

The `metrics` package layers probability, return, sizing, and strategy-based margin analytics directly onto `floe-go/pnl`. Every example below uses the canonical AAPL \$354.00 dataset (`2026-11-30 21:00 UTC`), followed by a precomputed 18-strategy comparison table covering both margin and cash accounts.

## Lognormal Finishing Probabilities

Under Black-Scholes lognormal dynamics (defaulting to risk-neutral drift `riskFreeRate - dividendYield = 3.6%`), compute the 7-day probability of finishing below \$343, between \$343 and \$365, or above \$365 at 25% annualized volatility:

```go
package main

import (
  "fmt"

  "github.com/FullStackCraft/floe-go/metrics"
)

func main() {
  params := metrics.LognormalPriceParams{
    Spot:          354,
    Volatility:    0.25,
    TimeToExpiry:  7.0 / 365.0,
    RiskFreeRate:  0.04,
    DividendYield: 0.004,
  }

  below, _ := metrics.ProbabilityOfFinishingBelow(343, params)
  between, _ := metrics.ProbabilityOfFinishingBetween(343, 365, params)
  above, _ := metrics.ProbabilityOfFinishingAbove(365, params)

  fmt.Printf("Below $343: %.2f%% | Between $343-$365: %.2f%% | Above $365: %.2f%%\n",
    below*100, between*100, above*100)
}
```

**Output:**

```text
Below $343: 18.03% | Between $343-$365: 63.06% | Above $365: 18.91%
```

## Position Metrics, Kelly Sizing & Annualized ROM

`metrics.CalculatePositionMetrics` integrates the expiration payoff against the lognormal horizon density to produce exact analytic POP, EV, average profit/loss, reward-to-risk ratio, and Kelly fraction for same-expiration strategies (and Simpson quadrature over standard normal space for calendars and diagonals):

```go
m, err := metrics.CalculatePositionMetrics(ironCondor, market, nil)
if err != nil {
  panic(err)
}
req, err := metrics.CalculateMarginRequirement(ironCondor, market, &metrics.MarginOptions{
  Account: metrics.AccountMargin,
})
if err != nil {
  panic(err)
}

rr, _ := metrics.RewardToRiskRatio(m.MaxProfit.Amount, m.MaxLoss.Amount)
kelly, _ := metrics.KellyFraction(*m.ProbabilityOfProfit, *m.AverageProfit/(*m.AverageLoss))
simpleRom, _ := metrics.AnnualizedReturn(
  m.MaxProfit.Amount/(*req.NetRequirement),
  *m.DaysToExpiration,
  nil,
)
fmt.Printf("POP: %.2f%% · EV: $%.2f · R:R: %.2fx · Kelly: %.2f%%\n",
  *m.ProbabilityOfProfit*100, *m.ExpectedValue, rr, kelly*100)
fmt.Printf("Initial margin: $%.2f · Applied proceeds: $%.2f · Net margin: $%.2f · Max ROM (simple): %.0f%%\n",
  *req.InitialRequirement, req.ProceedsApplied, *req.NetRequirement, simpleRom*100)
```

**Output:**

```text
POP: 67.74% · EV: -$7.64 · R:R: 0.30x · Kelly: -3.53%
Initial margin: $1060.02 · Applied proceeds: $293.39 · Net margin: $766.63 · Max ROM (simple): 1587%
```

## Margin vs Cash Account Rules

Short puts are cash-secured in cash accounts (proceeds are withheld from `ProceedsApplied`), while uncovered calls and American-style spreads are only permitted in margin accounts:

```go
cspMargin, _ := metrics.CalculateMarginRequirement(csp, market, &metrics.MarginOptions{Account: metrics.AccountMargin})
cspCash, _ := metrics.CalculateMarginRequirement(csp, market, &metrics.MarginOptions{Account: metrics.AccountCash})
icCash, _ := metrics.CalculateMarginRequirement(ironCondor, market, &metrics.MarginOptions{Account: metrics.AccountCash})

fmt.Printf("CSP margin net: $%.2f (short proceeds applied: $%.2f)\n", *cspMargin.NetRequirement, cspMargin.ProceedsApplied)
fmt.Printf("CSP cash net:   $%.2f (short proceeds applied: $%.2f)\n", *cspCash.NetRequirement, cspCash.ProceedsApplied)
fmt.Printf("IC cash:        permitted=%v (%s)\n", icCash.Permitted, icCash.Reason)
```

**Output:**

```text
CSP margin net: $6680.00 (short proceeds applied: $312.20)
CSP cash net:   $35000.00 (short proceeds applied: $0.00)
IC cash:        permitted=false (Uncovered calls are not permitted in a cash account)
```

## Stressed Scenario Evaluation

Pass a scenario override (`Spot`, `VolatilityShift`, `Drift`) to compare baseline risk-neutral expectations against a custom macro view (`spot: $348`, `drift: 12%`, `volatilityShift: +3%`):

```go
stressed, _ := metrics.CalculatePositionMetrics(ironCondor, market, &metrics.PositionMetricsOptions{
  PnLScenario: pnl.PnLScenario{Spot: pnl.Float64(348), VolatilityShift: 0.03},
  Drift:       pnl.Float64(0.12),
})
fmt.Printf("Stressed IC: POP %.2f%% · EV $%.2f\n", *stressed.ProbabilityOfProfit*100, *stressed.ExpectedValue)
```

**Output:**

```text
Stressed IC: POP 57.72% · EV -$102.44
```
