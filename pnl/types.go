// Package pnl provides profit and loss scenario analysis for stock and multi-leg
// option positions across underlying price, time, and implied volatility.
package pnl

import floe "github.com/FullStackCraft/floe-go"

// Float64 returns a pointer to v, useful for optional float64 fields.
func Float64(v float64) *float64 { return &v }

// Int64 returns a pointer to v, useful for optional int64 timestamp fields.
func Int64(v int64) *int64 { return &v }

// Int returns a pointer to v, useful for optional int count fields.
func Int(v int) *int { return &v }

// Bool returns a pointer to v, useful for optional boolean flags.
func Bool(v bool) *bool { return &v }

// PnLLegType identifies whether a leg is an option or stock position.
type PnLLegType string

const (
	LegTypeOption PnLLegType = "option"
	LegTypeStock  PnLLegType = "stock"
)

// PnLLeg represents a single stock or option leg in a position.
type PnLLeg struct {
	Type                PnLLegType      `json:"type"`
	ID                  string          `json:"id,omitempty"`
	OptionType          floe.OptionType `json:"optionType,omitempty"`
	Strike              float64         `json:"strike,omitempty"`
	ExpirationTimestamp int64           `json:"expirationTimestamp,omitempty"`
	Quantity            float64         `json:"quantity"`
	EntryPrice          float64         `json:"entryPrice"`
	ImpliedVolatility   *float64        `json:"impliedVolatility,omitempty"`
	Multiplier          *float64        `json:"multiplier,omitempty"`
}

// PnLPosition defines a single-underlying stock and/or option strategy.
type PnLPosition struct {
	ID     string   `json:"id,omitempty"`
	Symbol string   `json:"symbol,omitempty"`
	Legs   []PnLLeg `json:"legs"`
	Fees   float64  `json:"fees,omitempty"`
}

// PnLMarketContext holds the reference market state for valuing a position.
type PnLMarketContext struct {
	Spot          float64          `json:"spot"`
	AsOfTimestamp int64            `json:"asOfTimestamp"`
	RiskFreeRate  float64          `json:"riskFreeRate"`
	DividendYield float64          `json:"dividendYield,omitempty"`
	IVSurfaces    []floe.IVSurface `json:"ivSurfaces,omitempty"`
}

// PnLVolatilityModelKind identifies the scenario implied-volatility model.
type PnLVolatilityModelKind string

const (
	ModelConstant        PnLVolatilityModelKind = "constant"
	ModelStickyStrike    PnLVolatilityModelKind = "stickyStrike"
	ModelStickyMoneyness PnLVolatilityModelKind = "stickyMoneyness"
	ModelCoupled         PnLVolatilityModelKind = "coupled"
	ModelDynamic         PnLVolatilityModelKind = "dynamic"
	ModelCustom          PnLVolatilityModelKind = "custom"
)

// PnLVolatilityModel configures how implied volatility responds across scenarios.
type PnLVolatilityModel struct {
	Kind          PnLVolatilityModelKind `json:"kind"`
	BetaReturn    float64                `json:"betaReturn,omitempty"`
	BetaAbsReturn float64                `json:"betaAbsReturn,omitempty"`
	Skew          float64                `json:"skew,omitempty"`
	Curvature     float64                `json:"curvature,omitempty"`
	AnnualDrift   float64                `json:"annualDrift,omitempty"`
}

// PnLVolatilityContext is passed to a custom PnLVolatilityResolver callback.
type PnLVolatilityContext struct {
	Leg                 PnLLeg
	ReferenceSpot       float64
	ScenarioSpot        float64
	ReferenceTimestamp  int64
	EvaluationTimestamp int64
	TimeToExpiry        float64
	ElapsedTime         float64
	BaseIV              *float64
}

// PnLVolatilityResolver computes an annualized decimal implied volatility for a leg.
type PnLVolatilityResolver func(ctx PnLVolatilityContext) float64

// PnLScenario specifies hypothetical spot, evaluation time, and volatility assumptions.
type PnLScenario struct {
	Spot                *float64              `json:"spot,omitempty"`
	EvaluationTimestamp *int64                `json:"evaluationTimestamp,omitempty"`
	VolatilityShift     float64               `json:"volatilityShift,omitempty"`
	VolatilityModel     *PnLVolatilityModel   `json:"volatilityModel,omitempty"`
	VolatilityResolver  PnLVolatilityResolver `json:"-"`
}

// PnLOutputOptions controls optional detail, root search, and statistics outputs.
type PnLOutputOptions struct {
	IncludeExpirationCurve bool  `json:"includeExpirationCurve,omitempty"`
	IncludeLegBreakdown    bool  `json:"includeLegBreakdown,omitempty"`
	IncludeGreeks          bool  `json:"includeGreeks,omitempty"`
	IncludeBreakEvens      *bool `json:"includeBreakEvens,omitempty"`
	IncludeStatistics      *bool `json:"includeStatistics,omitempty"`
}

// PnLPointOptions combines scenario parameters and output flags for single-point evaluation.
type PnLPointOptions struct {
	PnLScenario
	PnLOutputOptions
}

// PnLPriceRange defines a uniform spot price grid [Min, Max] with Points coordinates.
type PnLPriceRange struct {
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Points int     `json:"points"`
}

// PnLRootSearch configures numerical break-even root refinement.
type PnLRootSearch struct {
	Min           *float64 `json:"min,omitempty"`
	Max           *float64 `json:"max,omitempty"`
	Samples       *int     `json:"samples,omitempty"`
	SpotTolerance *float64 `json:"spotTolerance,omitempty"`
	PnLTolerance  *float64 `json:"pnlTolerance,omitempty"`
}

// PnLCurveOptions configures P&L curve evaluation across spot prices.
type PnLCurveOptions struct {
	PnLScenario
	PnLOutputOptions
	PriceRange *PnLPriceRange `json:"priceRange,omitempty"`
	Spots      []float64      `json:"spots,omitempty"`
	RootSearch *PnLRootSearch `json:"rootSearch,omitempty"`
}

// PnLRegion represents a closed spot interval [Min, Max], where Max == nil means +infinity.
type PnLRegion struct {
	Min float64  `json:"min"`
	Max *float64 `json:"max"`
}

// PnLBoundKind classifies whether an expiration bound is finite, unlimited, or unavailable.
type PnLBoundKind string

const (
	BoundFinite      PnLBoundKind = "finite"
	BoundUnlimited   PnLBoundKind = "unlimited"
	BoundUnavailable PnLBoundKind = "unavailable"
)

// PnLBound describes a maximum profit or maximum loss bound.
type PnLBound struct {
	Kind   PnLBoundKind `json:"kind"`
	Amount float64      `json:"amount,omitempty"`
}

// PnLExpirationStatistics holds exact global profit and loss bounds at expiration.
type PnLExpirationStatistics struct {
	MaxProfit        PnLBound    `json:"maxProfit"`
	MaxLoss          PnLBound    `json:"maxLoss"`
	MaxProfitRegions []PnLRegion `json:"maxProfitRegions"`
	MaxLossRegions   []PnLRegion `json:"maxLossRegions"`
}

// PnLBreakEvenMethod indicates whether break-evens were found analytically or numerically.
type PnLBreakEvenMethod string

const (
	MethodAnalytic  PnLBreakEvenMethod = "analytic"
	MethodNumerical PnLBreakEvenMethod = "numerical"
)

// PnLBreakEvens holds isolated break-even prices and flat zero-P&L intervals.
type PnLBreakEvens struct {
	Prices    []float64          `json:"prices"`
	Ranges    []PnLRegion        `json:"ranges"`
	Domain    PnLRegion          `json:"domain"`
	Method    PnLBreakEvenMethod `json:"method"`
	Complete  bool               `json:"complete"`
	Converged bool               `json:"converged"`
}

// PnLSampledStatistics holds the min and max P&L observed on the evaluated grid.
type PnLSampledStatistics struct {
	MinPnL     float64 `json:"minPnL"`
	MaxPnL     float64 `json:"maxPnL"`
	MinPnLSpot float64 `json:"minPnLSpot"`
	MaxPnLSpot float64 `json:"maxPnLSpot"`
}

// PnLGreeks holds conventional fixed-IV Black-Scholes Greeks summed over signed units.
type PnLGreeks struct {
	Delta float64 `json:"delta"`
	Gamma float64 `json:"gamma"`
	Theta float64 `json:"theta"`
	Vega  float64 `json:"vega"`
	Rho   float64 `json:"rho"`
}

// PnLScenarioSensitivities holds finite-difference spot sensitivities including spot-dependent IV.
type PnLScenarioSensitivities struct {
	Delta float64 `json:"delta"`
	Gamma float64 `json:"gamma"`
	Bump  float64 `json:"bump"`
}

// PnLLegResult holds per-leg valuation detail before position-level fees.
type PnLLegResult struct {
	LegIndex          int      `json:"legIndex"`
	LegID             string   `json:"legId,omitempty"`
	TheoreticalPrice  float64  `json:"theoreticalPrice"`
	PositionValue     float64  `json:"positionValue"`
	PnL               float64  `json:"pnl"`
	ImpliedVolatility *float64 `json:"impliedVolatility,omitempty"`
	TimeToExpiry      *float64 `json:"timeToExpiry,omitempty"`
}

// PnLHorizon describes the position's natural evaluation horizon.
type PnLHorizon string

const (
	HorizonStock           PnLHorizon = "stock"
	HorizonExpiration      PnLHorizon = "expiration"
	HorizonFrontExpiration PnLHorizon = "frontExpiration"
)

// PnLScenarioMetadata describes the resolved scenario state.
type PnLScenarioMetadata struct {
	PositionID          string             `json:"positionId,omitempty"`
	Symbol              string             `json:"symbol,omitempty"`
	ReferenceSpot       float64            `json:"referenceSpot"`
	ReferenceTimestamp  int64              `json:"referenceTimestamp"`
	EvaluationTimestamp int64              `json:"evaluationTimestamp"`
	EarliestExpiration  *int64             `json:"earliestExpiration"`
	RemainingYears      *float64           `json:"remainingYears"`
	Horizon             PnLHorizon         `json:"horizon"`
	VolatilityModel     PnLVolatilityModel `json:"volatilityModel"`
	VolatilityShift     float64            `json:"volatilityShift"`
}

// PnLPoint holds the valuation of a position at one underlying spot price.
type PnLPoint struct {
	Spot                  float64                   `json:"spot"`
	PositionValue         float64                   `json:"positionValue"`
	PnL                   float64                   `json:"pnl"`
	TotalEntryCost        float64                   `json:"totalEntryCost"`
	ExpirationPnL         *float64                  `json:"expirationPnL,omitempty"`
	Legs                  []PnLLegResult            `json:"legs,omitempty"`
	Greeks                *PnLGreeks                `json:"greeks,omitempty"`
	ScenarioSensitivities *PnLScenarioSensitivities `json:"scenarioSensitivities,omitempty"`
}

// PnLPointResult combines a single-spot PnLPoint with its scenario metadata.
type PnLPointResult struct {
	PnLPoint
	Scenario PnLScenarioMetadata `json:"scenario"`
}

// PnLCurveMetadata holds curve-level metadata, break-evens, and statistics.
type PnLCurveMetadata struct {
	Scenario             PnLScenarioMetadata      `json:"scenario"`
	CurrentSpot          float64                  `json:"currentSpot"`
	PnLAtCurrentSpot     float64                  `json:"pnlAtCurrentSpot"`
	TotalEntryCost       float64                  `json:"totalEntryCost"`
	PriceRange           PnLPriceRange            `json:"priceRange"`
	BreakEvens           *PnLBreakEvens           `json:"breakEvens,omitempty"`
	ExpirationStatistics *PnLExpirationStatistics `json:"expirationStatistics,omitempty"`
	SampledStatistics    *PnLSampledStatistics    `json:"sampledStatistics,omitempty"`
}

// PnLCurveResult holds an evaluated P&L curve and its metadata.
type PnLCurveResult struct {
	PnLCurveMetadata
	Points []PnLPoint `json:"points"`
}

// PnLScenarioDimension names an axis of a 2D scenario surface.
type PnLScenarioDimension string

const (
	DimensionSpot            PnLScenarioDimension = "spot"
	DimensionTime            PnLScenarioDimension = "time"
	DimensionVolatilityShift PnLScenarioDimension = "volatilityShift"
)

// PnLScenarioAxis defines one strictly increasing axis of a 2D scenario surface.
type PnLScenarioAxis struct {
	Dimension PnLScenarioDimension `json:"dimension"`
	Values    []float64            `json:"values"`
}

// PnLSurfaceOptions configures a 2D scenario surface across two distinct dimensions.
type PnLSurfaceOptions struct {
	PnLScenario
	X PnLScenarioAxis `json:"x"`
	Y PnLScenarioAxis `json:"y"`
}

// PnLSurfaceResult holds a row-major 2D P&L grid and its metadata.
type PnLSurfaceResult struct {
	X         PnLScenarioAxis     `json:"x"`
	Y         PnLScenarioAxis     `json:"y"`
	Width     int                 `json:"width"`
	Height    int                 `json:"height"`
	PnL       []float64           `json:"pnl"`
	MinPnL    float64             `json:"minPnL"`
	MaxPnL    float64             `json:"maxPnL"`
	Scenario  PnLScenarioMetadata `json:"scenario"`
	FixedSpot float64             `json:"fixedSpot"`
}

// PnLSmileResult holds resolved decimal implied volatilities across strikes for one leg.
type PnLSmileResult struct {
	Strikes             []float64 `json:"strikes"`
	ImpliedVolatilities []float64 `json:"impliedVolatilities"`
}

// PnLEnvelopeResult holds pointwise minimum and maximum P&L across a set of stress scenarios.
type PnLEnvelopeResult struct {
	Spots  []float64 `json:"spots"`
	MinPnL []float64 `json:"minPnL"`
	MaxPnL []float64 `json:"maxPnL"`
}

// PnLBatchErrorMode controls how CalculatePnLCurves handles per-row errors.
type PnLBatchErrorMode string

const (
	BatchErrorThrow   PnLBatchErrorMode = "throw"
	BatchErrorCollect PnLBatchErrorMode = "collect"
)

// PnLBatchItem specifies one row in CalculatePnLCurves, either via Prepared or Position + Market.
type PnLBatchItem struct {
	Position *PnLPosition         `json:"position,omitempty"`
	Market   *PnLMarketContext    `json:"market,omitempty"`
	Prepared *PreparedPnLPosition `json:"-"`
	Options  *PnLCurveOptions     `json:"options,omitempty"`
}

// PnLBatchOptions configures shared curve options and error handling for CalculatePnLCurves.
type PnLBatchOptions struct {
	PnLCurveOptions
	OnError PnLBatchErrorMode `json:"onError,omitempty"`
}

// PnLBatchRow represents one evaluated (or failed in collect mode) row of a PnLCurveBatch.
type PnLBatchRow struct {
	Index            int         `json:"index"`
	PositionID       string      `json:"positionId,omitempty"`
	Offset           int         `json:"offset"`
	Length           int         `json:"length"`
	GridIndex        int         `json:"gridIndex"`
	SignificantSpots []float64   `json:"significantSpots,omitempty"`
	Points           []PnLPoint  `json:"points,omitempty"`
	Error            string      `json:"error,omitempty"`
	PnLCurveMetadata
}

// PnLCurveBatch holds packed P&L curves across shared coordinate grids.
type PnLCurveBatch struct {
	Grids          [][]float64   `json:"grids"`
	PnL            []float64     `json:"pnl"`
	Rows           []PnLBatchRow `json:"rows"`
	PositionIDs    []string      `json:"positionIds"`
	PointsPerCurve *int          `json:"pointsPerCurve"`
}
