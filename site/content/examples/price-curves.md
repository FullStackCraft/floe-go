---
title: Price Curves
description: Compare lognormal, Gaussian, and Breeden-Litzenberger option-implied terminal price distributions overlaid on expiration P&L.
order: 10
---

The `price` package computes terminal density per dollar, cumulative probabilities (CDF), and equal-tail `1σ` / `2σ` / `3σ` expected-move intervals on the exact same underlying price grid as `floe-go/pnl`. Below is a walkthrough using a 30-day AAPL \$200 scenario (`2026-01-05 00:00 UTC`, 25% base volatility, and an 80/20 mixture of 85%/150% volatility calls for heavier tails), followed by dual-axis overlay diagrams.

## Lognormal, Gaussian, and Option-Implied Curves

```go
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
imp, _ := price.CalculatePriceCurve(market, price.PriceCurveOptions{
  EvaluationTimestamp: evalTS,
  Model:               &price.PriceModel{Kind: price.ModelImplied, CallOptions: callOptions},
  Spots:               spots,
})

fmt.Printf("Lognormal: mean=$%.2f median=$%.2f SD=$%.2f 1σ=[$%.2f, $%.2f]\n",
  ln.Mean, ln.Median, ln.StandardDeviation, ln.ExpectedMoves.OneSigma.Lower, ln.ExpectedMoves.OneSigma.Upper)
fmt.Printf("Gaussian:  mean=$%.2f SD=$%.2f 1σ=[$%.2f, $%.2f]\n",
  gs.Mean, gs.StandardDeviation, gs.ExpectedMoves.OneSigma.Lower, gs.ExpectedMoves.OneSigma.Upper)
fmt.Printf("Implied:   mean=$%.2f median=$%.2f SD=$%.2f rawMass=%.6f clipped=%d\n",
  imp.Mean, imp.Median, imp.StandardDeviation, imp.Diagnostics.RawMass, imp.Diagnostics.ClippedStrikes)
```

**Output:**

```text
Lognormal: mean=$200.00 median=$199.49 SD=$14.35 1σ=[$185.69, $214.31]
Gaussian:  mean=$200.00 SD=$14.33 1σ=[$185.67, $214.33]
Implied:   mean=$200.59 median=$200.12 SD=$14.60 rawMass=0.999986 clipped=0
```
