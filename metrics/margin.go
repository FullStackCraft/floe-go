package metrics

import (
	"fmt"
	"math"
	"sort"
	"time"

	floe "github.com/FullStackCraft/floe-go"
	"github.com/FullStackCraft/floe-go/blackscholes"
	"github.com/FullStackCraft/floe-go/pnl"
)

// MarginAccount specifies margin or cash account rules.
type MarginAccount string

const (
	AccountMargin MarginAccount = "margin"
	AccountCash   MarginAccount = "cash"
)

// ExerciseStyle specifies American or European option exercise rules.
type ExerciseStyle string

const (
	ExerciseAmerican ExerciseStyle = "american"
	ExerciseEuropean ExerciseStyle = "european"
)

// MarginOptions configures CalculateMarginRequirement.
type MarginOptions struct {
	Account         MarginAccount `json:"account,omitempty"`
	BroadBasedIndex bool          `json:"broadBasedIndex,omitempty"`
	LeverageFactor  *float64      `json:"leverageFactor,omitempty"`
	ExerciseStyle   ExerciseStyle `json:"exerciseStyle,omitempty"`
}

// MarginRule names the Cboe Rule 10.3 / Regulation T rule applied to a component.
type MarginRule string

const (
	RuleLongOption           MarginRule = "longOption"
	RuleLongOptionMarginable MarginRule = "longOptionMarginable"
	RuleLongStock            MarginRule = "longStock"
	RuleShortStock           MarginRule = "shortStock"
	RuleCoveredCall          MarginRule = "coveredCall"
	RuleCoveredPut           MarginRule = "coveredPut"
	RuleUncoveredCall        MarginRule = "uncoveredCall"
	RuleUncoveredPut         MarginRule = "uncoveredPut"
	RuleUncoveredStraddle    MarginRule = "uncoveredStraddle"
	RuleCashSecuredPut       MarginRule = "cashSecuredPut"
	RuleSpread               MarginRule = "spread"
)

// MarginComponent describes one matched rule and its initial margin contribution.
type MarginComponent struct {
	Rule   MarginRule `json:"rule"`
	Legs   []int      `json:"legs"`
	Amount float64    `json:"amount"`
}

// MarginRequirement holds the strategy-based initial margin result.
type MarginRequirement struct {
	Permitted          bool              `json:"permitted"`
	Reason             string            `json:"reason,omitempty"`
	InitialRequirement *float64          `json:"initialRequirement"`
	ShortProceeds      float64           `json:"shortProceeds"`
	ProceedsApplied    float64           `json:"proceedsApplied"`
	NetRequirement     *float64          `json:"netRequirement"`
	Components         []MarginComponent `json:"components"`
}

type marginLot struct {
	leg        int
	optType    floe.OptionType
	long       bool
	strike     float64
	expiration int64
	units      float64
	price      float64
}

type stockLot struct {
	leg   int
	units float64
	price float64
}

type marginTreatment struct {
	permitted  bool
	reason     string
	total      float64
	withheld   float64
	components []MarginComponent
}

func addUTCMonths(timestampMs int64, months int) int64 {
	return time.UnixMilli(timestampMs).UTC().AddDate(0, months, 0).UnixMilli()
}

func maximumPotentialLoss(lots []marginLot) float64 {
	strikeSet := make(map[float64]struct{}, len(lots))
	for _, l := range lots {
		strikeSet[l.strike] = struct{}{}
	}
	worst := 0.0
	for price := range strikeSet {
		val := 0.0
		for _, l := range lots {
			sign := -1.0
			if l.long {
				sign = 1.0
			}
			val += sign * l.units * blackscholes.IntrinsicValue(price, l.strike, l.optType)
		}
		if val < worst {
			worst = val
		}
	}
	return -worst
}

func pairLots(shorts, longs []marginLot) []marginLot {
	var matched []marginLot
	order := make([]*marginLot, len(shorts))
	for i := range shorts {
		order[i] = &shorts[i]
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].expiration != order[j].expiration {
			return order[i].expiration > order[j].expiration
		}
		return order[i].strike < order[j].strike
	})

	for _, short := range order {
		for short.units > 0 {
			bestIdx := -1
			for idx := range longs {
				long := &longs[idx]
				if long.optType != short.optType || long.units <= 0 || long.expiration < short.expiration {
					continue
				}
				if bestIdx < 0 {
					bestIdx = idx
					continue
				}
				best := &longs[bestIdx]
				if long.expiration < best.expiration ||
					(long.expiration == best.expiration && math.Abs(long.strike-short.strike) < math.Abs(best.strike-short.strike)) {
					bestIdx = idx
				}
			}
			if bestIdx < 0 {
				break
			}
			best := &longs[bestIdx]
			units := math.Min(short.units, best.units)
			sCopy := *short
			sCopy.units = units
			bCopy := *best
			bCopy.units = units
			matched = append(matched, sCopy, bCopy)
			short.units -= units
			best.units -= units
		}
	}
	return matched
}

// CalculateMarginRequirement computes strategy-based initial margin under Cboe Rule 10.3 and Regulation T.
func CalculateMarginRequirement(
	position pnl.PnLPosition,
	market pnl.PnLMarketContext,
	options *MarginOptions,
) (*MarginRequirement, error) {
	prep, err := pnl.PreparePnLPosition(position, market)
	if err != nil {
		return nil, err
	}

	account := AccountMargin
	style := ExerciseAmerican
	leverageRaw := 1.0
	broadBased := false
	if options != nil {
		if options.Account != "" {
			account = options.Account
		}
		if options.ExerciseStyle != "" {
			style = options.ExerciseStyle
		}
		if options.LeverageFactor != nil {
			leverageRaw = *options.LeverageFactor
		}
		broadBased = options.BroadBasedIndex
	}

	if account != AccountMargin && account != AccountCash {
		return nil, fmt.Errorf("Invalid account")
	}
	if style != ExerciseAmerican && style != ExerciseEuropean {
		return nil, fmt.Errorf("Invalid exercise style")
	}
	leverage, err := finite(leverageRaw, "leverage factor", minPositiveFloat)
	if err != nil {
		return nil, err
	}

	baseRate := 0.2
	if broadBased {
		baseRate = 0.15
	}
	rate := baseRate * leverage
	floor := 0.1 * leverage

	spot, asOf, _, _ := prep.MarketParameters()
	nineMonths := addUTCMonths(asOf, 9)
	legs := prep.Legs()

	var lots []marginLot
	var stock []stockLot
	shortProceeds := 0.0
	expSet := make(map[int64]struct{})

	for i, leg := range legs {
		if leg.Type == pnl.LegTypeStock {
			stock = append(stock, stockLot{leg: i, units: leg.Quantity, price: leg.EntryPrice})
			if leg.Quantity < 0 {
				shortProceeds -= leg.Quantity * leg.EntryPrice
			}
			continue
		}
		mult := 100.0
		if leg.Multiplier != nil {
			mult = *leg.Multiplier
		}
		units := math.Abs(leg.Quantity) * mult
		isLong := leg.Quantity > 0
		lots = append(lots, marginLot{
			leg:        i,
			optType:    leg.OptionType,
			long:       isLong,
			strike:     leg.Strike,
			expiration: leg.ExpirationTimestamp,
			units:      units,
			price:      leg.EntryPrice,
		})
		expSet[leg.ExpirationTimestamp] = struct{}{}
		if !isLong {
			shortProceeds += units * leg.EntryPrice
		}
	}
	oneExpiration := len(expSet) <= 1

	uncovered := func(l marginLot) float64 {
		var otm, floorBase float64
		if l.optType == floe.Call {
			otm = math.Max(0, l.strike-spot)
			floorBase = spot
		} else {
			otm = math.Max(0, spot-l.strike)
			floorBase = l.strike
		}
		return l.price + math.Max(rate*spot-otm, floor*floorBase)
	}

	type shortNeed struct {
		lot   marginLot
		units float64
		need  float64
	}

	uncoveredShorts := func(shorts []marginLot, outComponents *[]MarginComponent) float64 {
		side := func(optType floe.OptionType) []shortNeed {
			var items []shortNeed
			for _, l := range shorts {
				if l.optType == optType && l.units > 0 {
					items = append(items, shortNeed{lot: l, units: l.units, need: uncovered(l)})
				}
			}
			sort.SliceStable(items, func(i, j int) bool { return items[i].need > items[j].need })
			return items
		}
		calls := side(floe.Call)
		puts := side(floe.Put)
		total := 0.0
		add := func(rule MarginRule, legIndices []int, amount float64) {
			total += amount
			if outComponents != nil {
				*outComponents = append(*outComponents, MarginComponent{Rule: rule, Legs: legIndices, Amount: amount})
			}
		}

		i, j := 0, 0
		for i < len(calls) && j < len(puts) {
			c, p := &calls[i], &puts[j]
			units := math.Min(c.units, p.units)
			perUnit := p.need + c.lot.price
			if c.need >= p.need {
				perUnit = c.need + p.lot.price
			}
			add(RuleUncoveredStraddle, []int{c.lot.leg, p.lot.leg}, units*perUnit)
			c.units -= units
			p.units -= units
			if c.units == 0 {
				i++
			}
			if p.units == 0 {
				j++
			}
		}
		for ; i < len(calls); i++ {
			add(RuleUncoveredCall, []int{calls[i].lot.leg}, calls[i].units*calls[i].need)
		}
		for ; j < len(puts); j++ {
			add(RuleUncoveredPut, []int{puts[j].lot.leg}, puts[j].units*puts[j].need)
		}
		return total
	}

	assess := func(spreads bool) marginTreatment {
		components := []MarginComponent{}
		total := 0.0
		withheld := 0.0
		add := func(rule MarginRule, legIndices []int, amount float64) {
			components = append(components, MarginComponent{Rule: rule, Legs: legIndices, Amount: amount})
			total += amount
		}
		refuse := func(reason string) marginTreatment {
			return marginTreatment{permitted: false, reason: reason, components: []MarginComponent{}}
		}

		callCover, putCover := 0.0, 0.0
		for _, s := range stock {
			if s.units > 0 {
				factor := 0.5
				if account == AccountCash {
					factor = 1.0
				}
				add(RuleLongStock, []int{s.leg}, s.units*s.price*factor)
				callCover += s.units
			} else {
				if account == AccountCash {
					return refuse("Short stock is not permitted in a cash account")
				}
				add(RuleShortStock, []int{s.leg}, -s.units*s.price*1.5)
				putCover -= s.units
			}
		}

		var shorts, longs []marginLot
		for _, l := range lots {
			if l.long {
				longs = append(longs, l)
			} else {
				shorts = append(shorts, l)
			}
		}
		sort.SliceStable(shorts, func(i, j int) bool { return uncovered(shorts[i]) > uncovered(shorts[j]) })

		for idx := range shorts {
			lot := &shorts[idx]
			isCall := lot.optType == floe.Call
			avail := putCover
			if isCall {
				avail = callCover
			}
			units := math.Min(avail, lot.units)
			if !(units > 0) {
				continue
			}
			var coverLegs []int
			for _, s := range stock {
				if (isCall && s.units > 0) || (!isCall && s.units < 0) {
					coverLegs = append(coverLegs, s.leg)
				}
			}
			coverLegs = append(coverLegs, lot.leg)
			rule := RuleCoveredPut
			if isCall {
				rule = RuleCoveredCall
			}
			add(rule, coverLegs, 0)
			lot.units -= units
			if isCall {
				callCover -= units
			} else {
				putCover -= units
			}
		}

		if spreads && (account == AccountMargin || (style == ExerciseEuropean && oneExpiration)) {
			var remShorts []marginLot
			for _, l := range shorts {
				if l.units > 0 {
					remShorts = append(remShorts, l)
				}
			}
			group := pairLots(remShorts, longs)
			shorts = remShorts
			if len(group) > 0 {
				loss := maximumPotentialLoss(group)
				var shortSide []marginLot
				legIdxSet := make(map[int]struct{})
				for _, l := range group {
					legIdxSet[l.leg] = struct{}{}
					if !l.long {
						shortSide = append(shortSide, l)
					}
				}
				legIndices := make([]int, 0, len(legIdxSet))
				for idx := range legIdxSet {
					legIndices = append(legIndices, idx)
				}
				sort.Ints(legIndices)
				spreadReq := loss
				if account == AccountMargin {
					shortCopy := make([]marginLot, len(shortSide))
					copy(shortCopy, shortSide)
					spreadReq = math.Min(uncoveredShorts(shortCopy, nil), loss)
				}
				add(RuleSpread, legIndices, spreadReq)
				for _, l := range group {
					if l.long {
						add(RuleLongOption, []int{l.leg}, l.units*l.price)
					}
				}
			}
		}

		var rest []marginLot
		for _, l := range shorts {
			if l.units > 0 {
				rest = append(rest, l)
			}
		}
		if account == AccountCash {
			for _, l := range rest {
				if l.optType == floe.Call {
					return refuse("Uncovered calls are not permitted in a cash account")
				}
				add(RuleCashSecuredPut, []int{l.leg}, l.units*l.strike)
				withheld += l.units * l.price
			}
		} else {
			total += uncoveredShorts(rest, &components)
		}

		for _, l := range longs {
			if !(l.units > 0) {
				continue
			}
			marginable := account == AccountMargin && l.expiration > nineMonths
			if marginable {
				add(RuleLongOptionMarginable, []int{l.leg}, l.units*l.price*0.75)
			} else {
				add(RuleLongOption, []int{l.leg}, l.units*l.price)
			}
		}

		return marginTreatment{permitted: true, total: total, withheld: withheld, components: components}
	}

	tWithSpreads := assess(true)
	tSeparate := assess(false)
	var allowed []marginTreatment
	if tWithSpreads.permitted {
		allowed = append(allowed, tWithSpreads)
	}
	if tSeparate.permitted {
		allowed = append(allowed, tSeparate)
	}
	if len(allowed) == 0 {
		return &MarginRequirement{
			Permitted:          false,
			Reason:             tSeparate.reason,
			InitialRequirement: nil,
			ShortProceeds:      shortProceeds,
			ProceedsApplied:    0,
			NetRequirement:     nil,
			Components:         []MarginComponent{},
		}, nil
	}

	best := allowed[0]
	for _, cand := range allowed[1:] {
		if cand.total < best.total {
			best = cand
		}
	}
	proceedsApplied := shortProceeds - best.withheld
	initReq := best.total
	netReq := math.Max(0, best.total-proceedsApplied)

	return &MarginRequirement{
		Permitted:          true,
		InitialRequirement: &initReq,
		ShortProceeds:      shortProceeds,
		ProceedsApplied:    proceedsApplied,
		NetRequirement:     &netReq,
		Components:         best.components,
	}, nil
}
