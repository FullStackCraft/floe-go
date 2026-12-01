package pnl

import (
	"math"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
)

const testDayMs int64 = 86400000
const testYearMs int64 = 31536000000

type namedStrategy struct {
	Name     string
	Position PnLPosition
}

var exampleSmiles = map[int][]float64{
	7:   {30.7, 29.7, 28.8, 28, 27.2, 26.6, 26, 25.5, 25, 24.6, 24.3, 24, 23.8, 23.7, 23.6, 23.5, 23.5},
	30:  {30.9, 30.3, 29.6, 29.1, 28.6, 28.1, 27.7, 27.3, 27, 26.7, 26.5, 26.2, 26.1, 25.9, 25.8, 25.7, 25.7},
	540: {29.8, 29.5, 29.3, 29, 28.8, 28.6, 28.4, 28.2, 28, 27.8, 27.7, 27.5, 27.4, 27.3, 27.2, 27.1, 27},
}

func exampleData(asOfTimestamp int64, spot float64) (PnLMarketContext, []namedStrategy) {
	riskFreeRate := 0.04
	dividendYield := 0.004

	step := 50.0
	for _, candidate := range []float64{1, 2.5, 5, 10, 25} {
		if candidate >= spot*0.012 {
			step = candidate
			break
		}
	}
	atm := math.Round(spot/step) * step
	strikes := make([]float64, 17)
	for i := 0; i < 17; i++ {
		strikes[i] = atm + float64(i-8)*step
	}

	var surfaces []floe.IVSurface
	for _, days := range []int{7, 30, 540} {
		ivs := exampleSmiles[days]
		for _, pc := range []floe.OptionType{floe.Call, floe.Put} {
			rawCopy := make([]float64, len(ivs))
			smoothCopy := make([]float64, len(ivs))
			strikesCopy := make([]float64, len(strikes))
			copy(rawCopy, ivs)
			copy(smoothCopy, ivs)
			copy(strikesCopy, strikes)
			surfaces = append(surfaces, floe.IVSurface{
				PutCall:        pc,
				ExpirationDate: asOfTimestamp + int64(days)*testDayMs,
				Strikes:        strikesCopy,
				RawIVs:         rawCopy,
				SmoothedIVs:    smoothCopy,
			})
		}
	}

	market := PnLMarketContext{
		Spot:          spot,
		AsOfTimestamp: asOfTimestamp,
		RiskFreeRate:  riskFreeRate,
		DividendYield: dividendYield,
		IVSurfaces:    surfaces,
	}

	option := func(optType floe.OptionType, quantity float64, offset int, days int) PnLLeg {
		strike := atm + float64(offset)*step
		iv := exampleSmiles[days][offset+8] / 100.0
		entryPrice := blackscholes.BlackScholes(floe.BlackScholesParams{
			Spot:          spot,
			Strike:        strike,
			OptionType:    optType,
			TimeToExpiry:  float64(days) / 365.0,
			Volatility:    iv,
			RiskFreeRate:  riskFreeRate,
			DividendYield: dividendYield,
		})
		return PnLLeg{
			Type:                LegTypeOption,
			OptionType:          optType,
			Quantity:            quantity,
			Strike:              strike,
			ExpirationTimestamp: asOfTimestamp + int64(days)*testDayMs,
			ImpliedVolatility:   Float64(iv),
			EntryPrice:          entryPrice,
		}
	}
	c := func(q float64, k int, d int) PnLLeg { return option(floe.Call, q, k, d) }
	p := func(q float64, k int, d int) PnLLeg { return option(floe.Put, q, k, d) }
	stock := PnLLeg{Type: LegTypeStock, Quantity: 100, EntryPrice: spot}
	makeStrat := func(id, name string, legs ...PnLLeg) namedStrategy {
		return namedStrategy{
			Name:     name,
			Position: PnLPosition{ID: id, Symbol: "AAPL", Legs: legs},
		}
	}

	strategies := []namedStrategy{
		makeStrat("CC", "Covered call", stock, c(-1, 1, 7)),
		makeStrat("CSP", "Cash-secured put", p(-1, -1, 7)),
		makeStrat("LC", "Long call", c(1, 0, 7)),
		makeStrat("LP", "Long put", p(1, 0, 7)),
		makeStrat("CDS", "Call debit spread", c(1, -1, 7), c(-1, 1, 7)),
		makeStrat("CCS", "Call credit spread", c(-1, -1, 7), c(1, 1, 7)),
		makeStrat("PDS", "Put debit spread", p(1, 1, 7), p(-1, -1, 7)),
		makeStrat("PCS", "Put credit spread", p(-1, 1, 7), p(1, -1, 7)),
		makeStrat("LSTRAD", "Long straddle", c(1, 0, 7), p(1, 0, 7)),
		makeStrat("LSTRANGLE", "Long strangle", p(1, -2, 7), c(1, 2, 7)),
		makeStrat("LCCS", "Long call calendar", c(-1, 0, 7), c(1, 0, 30)),
		makeStrat("LPCS", "Long put calendar", p(-1, 0, 7), p(1, 0, 30)),
		makeStrat("SCCS", "Short call calendar", c(1, 0, 7), c(-1, 0, 30)),
		makeStrat("SPCS", "Short put calendar", p(1, 0, 7), p(-1, 0, 30)),
		makeStrat("LEAPS", "Call LEAPS", c(1, -4, 540)),
		makeStrat("PLEAPS", "Put LEAPS", p(1, 4, 540)),
		makeStrat("IC", "Iron condor", p(1, -4, 7), p(-1, -2, 7), c(-1, 2, 7), c(1, 4, 7)),
		makeStrat("BF", "Call butterfly", c(1, -2, 7), c(-2, 0, 7), c(1, 2, 7)),
	}
	return market, strategies
}
