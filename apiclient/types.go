// Package apiclient provides HTTP clients for Hindsight, dealer minute-surface, and AMT datasets.
package apiclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// HindsightDataRequest filters economic event data.
type HindsightDataRequest struct {
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	Country       string `json:"country,omitempty"`
	MinVolatility int    `json:"min_volatility,omitempty"`
	Event         string `json:"event,omitempty"`
}

// DealerMinuteSurfacesRequest filters historical minute surfaces.
type DealerMinuteSurfacesRequest struct {
	Symbol    string `json:"symbol"`
	TradeDate string `json:"trade_date"`
}

// AMTRequest identifies one AMT dataset row.
type AMTRequest struct {
	Symbol    string `json:"symbol"`
	SessionID string `json:"session_id"`
}

// HindsightEvent is one economic event row.
type HindsightEvent struct {
	ID          int        `json:"id"`
	EventID     string     `json:"event_id"`
	Date        string     `json:"date"`
	Time        string     `json:"time"`
	Timezone    string     `json:"timezone"`
	Country     string     `json:"country"`
	CountryCode string     `json:"country_code"`
	EventName   string     `json:"event_name"`
	Volatility  int        `json:"volatility"`
	Actual      *string    `json:"actual"`
	Forecast    *string    `json:"forecast"`
	Previous    *string    `json:"previous"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
}

// SurfacePoint is one point in a minute-level surface.
type SurfacePoint struct {
	Strike float64 `json:"strike,omitempty"`
	Call   float64 `json:"call,omitempty"`
	Put    float64 `json:"put,omitempty"`
	Net    float64 `json:"net,omitempty"`
	// Value, X, and Y are retained for legacy surface payloads.
	Value float64 `json:"value,omitempty"`
	X     float64 `json:"x,omitempty"`
	Y     float64 `json:"y,omitempty"`
}

// MinuteSurface stores all required minute-level surfaces.
type MinuteSurface struct {
	Gamma []SurfacePoint `json:"gamma"`
	Vanna []SurfacePoint `json:"vanna"`
	Charm []SurfacePoint `json:"charm"`
	IV    []SurfacePoint `json:"iv"`
}

// DealerMinuteSurface is one historical minute-surface row.
type DealerMinuteSurface struct {
	ID            string         `json:"id"`
	RunAt         *time.Time     `json:"run_at,omitempty"`
	Symbol        string         `json:"symbol"`
	TradeDate     string         `json:"trade_date"`
	MinuteTS      *time.Time     `json:"minute_ts,omitempty"`
	SessionMinute int            `json:"session_minute"`
	Spot          float64        `json:"spot"`
	VIX           float64        `json:"vix"`
	Surfaces      MinuteSurface  `json:"surfaces"`
	Metadata      map[string]any `json:"metadata"`
}

// UnmarshalJSON accepts both the normalized SDK field name (surfaces) and the
// VannaCharm REST wire field (surfaces_jsonb) while keeping Surfaces stable for
// existing SDK consumers.
func (d *DealerMinuteSurface) UnmarshalJSON(data []byte) error {
	type alias DealerMinuteSurface
	wire := struct {
		alias
		SurfacesJSONB *MinuteSurface `json:"surfaces_jsonb"`
		MetadataJSONB map[string]any `json:"metadata_jsonb"`
	}{}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*d = DealerMinuteSurface(wire.alias)
	if wire.SurfacesJSONB != nil {
		d.Surfaces = *wire.SurfacesJSONB
	}
	if wire.MetadataJSONB != nil {
		d.Metadata = wire.MetadataJSONB
	}
	return nil
}

// AMTSessionStatsRow is one AMT session stats row.
type AMTSessionStatsRow struct {
	Symbol      string         `json:"symbol"`
	SessionID   string         `json:"session_id"`
	SessionData map[string]any `json:"session_data"`
}

// AMTEventsRow is one AMT minute-events row.
type AMTEventsRow struct {
	Symbol    string           `json:"symbol"`
	SessionID string           `json:"session_id"`
	Events    []map[string]any `json:"events"`
}

// --- AMT Event Categories & Codes ---

// AMTEventCategory groups related AMT events.
type AMTEventCategory string

const (
	AMTCategoryTPO       AMTEventCategory = "TPO"
	AMTCategoryPrice     AMTEventCategory = "Price"
	AMTCategoryVolume    AMTEventCategory = "Volume"
	AMTCategorySession   AMTEventCategory = "Session"
	AMTCategoryOvernight AMTEventCategory = "Overnight"
)

// AMTEventCode identifies a specific AMT event (66 codes across 5 categories).
type AMTEventCode string

// TPO Events
const (
	AMTTPONewPrint          AMTEventCode = "TPO_NEW_PRINT"
	AMTTPOPeriodFirstPrint  AMTEventCode = "TPO_PERIOD_FIRST_PRINT"
	AMTTPOFirst3Wide        AMTEventCode = "TPO_FIRST_3WIDE"
	AMTTPOFirst4Wide        AMTEventCode = "TPO_FIRST_4WIDE"
	AMTTPOFirst5Wide        AMTEventCode = "TPO_FIRST_5WIDE"
	AMTTPOSinglePrintCreate AMTEventCode = "TPO_SINGLE_PRINT_CREATED"
	AMTTPOSinglePrintFilled AMTEventCode = "TPO_SINGLE_PRINT_FILLED"
	AMTTPOPoorHigh          AMTEventCode = "TPO_POOR_HIGH"
	AMTTPOPoorLow           AMTEventCode = "TPO_POOR_LOW"
	AMTTPOExcessHigh        AMTEventCode = "TPO_EXCESS_HIGH"
	AMTTPOExcessLow         AMTEventCode = "TPO_EXCESS_LOW"
)

// Price Cross Events
const (
	AMTPriceNHOD             AMTEventCode = "PRICE_NHOD"
	AMTPriceNLOD             AMTEventCode = "PRICE_NLOD"
	AMTPriceCrossHBUp        AMTEventCode = "PRICE_CROSS_HB_UP"
	AMTPriceCrossHBDown      AMTEventCode = "PRICE_CROSS_HB_DOWN"
	AMTPriceCrossTPOCUp      AMTEventCode = "PRICE_CROSS_TPOC_UP"
	AMTPriceCrossTPOCDown    AMTEventCode = "PRICE_CROSS_TPOC_DOWN"
	AMTPriceCrossVPOCUp      AMTEventCode = "PRICE_CROSS_VPOC_UP"
	AMTPriceCrossVPOCDown    AMTEventCode = "PRICE_CROSS_VPOC_DOWN"
	AMTPriceCrossVAHUp       AMTEventCode = "PRICE_CROSS_VAH_UP"
	AMTPriceCrossVAHDown     AMTEventCode = "PRICE_CROSS_VAH_DOWN"
	AMTPriceCrossVALUp       AMTEventCode = "PRICE_CROSS_VAL_UP"
	AMTPriceCrossVALDown     AMTEventCode = "PRICE_CROSS_VAL_DOWN"
	AMTPriceCrossORHighUp    AMTEventCode = "PRICE_CROSS_OR_HIGH_UP"
	AMTPriceCrossORHighDown  AMTEventCode = "PRICE_CROSS_OR_HIGH_DOWN"
	AMTPriceCrossORLowUp     AMTEventCode = "PRICE_CROSS_OR_LOW_UP"
	AMTPriceCrossORLowDown   AMTEventCode = "PRICE_CROSS_OR_LOW_DOWN"
	AMTPriceCrossIBHighUp    AMTEventCode = "PRICE_CROSS_IB_HIGH_UP"
	AMTPriceCrossIBHighDown  AMTEventCode = "PRICE_CROSS_IB_HIGH_DOWN"
	AMTPriceCrossIBLowUp     AMTEventCode = "PRICE_CROSS_IB_LOW_UP"
	AMTPriceCrossIBLowDown   AMTEventCode = "PRICE_CROSS_IB_LOW_DOWN"
	AMTPriceCrossPHODUp      AMTEventCode = "PRICE_CROSS_PHOD_UP"
	AMTPriceCrossPHODDown    AMTEventCode = "PRICE_CROSS_PHOD_DOWN"
	AMTPriceCrossPLODUp      AMTEventCode = "PRICE_CROSS_PLOD_UP"
	AMTPriceCrossPLODDown    AMTEventCode = "PRICE_CROSS_PLOD_DOWN"
	AMTPriceCrossPrevCloseUp AMTEventCode = "PRICE_CROSS_PREV_CLOSE_UP"
	AMTPriceCrossPrevCloseDn AMTEventCode = "PRICE_CROSS_PREV_CLOSE_DOWN"
	AMTPriceCrossPrevOpenUp  AMTEventCode = "PRICE_CROSS_PREV_OPEN_UP"
	AMTPriceCrossPrevOpenDn  AMTEventCode = "PRICE_CROSS_PREV_OPEN_DOWN"
	AMTPriceCrossONHUp       AMTEventCode = "PRICE_CROSS_ONH_UP"
	AMTPriceCrossONHDown     AMTEventCode = "PRICE_CROSS_ONH_DOWN"
	AMTPriceCrossONLUp       AMTEventCode = "PRICE_CROSS_ONL_UP"
	AMTPriceCrossONLDown     AMTEventCode = "PRICE_CROSS_ONL_DOWN"
	AMTPriceCrossVWAPUp      AMTEventCode = "PRICE_CROSS_VWAP_UP"
	AMTPriceCrossVWAPDown    AMTEventCode = "PRICE_CROSS_VWAP_DOWN"
	AMTPriceCrossVWAPSD1Up   AMTEventCode = "PRICE_CROSS_VWAP_SD1_UP"
	AMTPriceCrossVWAPSD1Dn   AMTEventCode = "PRICE_CROSS_VWAP_SD1_DOWN"
	AMTPriceCrossVWAPSD2Up   AMTEventCode = "PRICE_CROSS_VWAP_SD2_UP"
	AMTPriceCrossVWAPSD2Dn   AMTEventCode = "PRICE_CROSS_VWAP_SD2_DOWN"
)

// Volume Profile Events
const (
	AMTVolVPOCShiftUp     AMTEventCode = "VOL_VPOC_SHIFT_UP"
	AMTVolVPOCShiftDown   AMTEventCode = "VOL_VPOC_SHIFT_DOWN"
	AMTVolVAMigrationUp   AMTEventCode = "VOL_VA_MIGRATION_UP"
	AMTVolVAMigrationDown AMTEventCode = "VOL_VA_MIGRATION_DOWN"
	AMTVolVAExpanding     AMTEventCode = "VOL_VA_EXPANDING"
	AMTVolVAContracting   AMTEventCode = "VOL_VA_CONTRACTING"
)

// Session Structure Events
const (
	AMTSessionPeriodTransition AMTEventCode = "SESSION_PERIOD_TRANSITION"
	AMTSessionOREstablished    AMTEventCode = "SESSION_OR_ESTABLISHED"
	AMTSessionIBEstablished    AMTEventCode = "SESSION_IB_ESTABLISHED"
	AMTSessionIBExtensionUp    AMTEventCode = "SESSION_IB_EXTENSION_UP"
	AMTSessionIBExtensionDown  AMTEventCode = "SESSION_IB_EXTENSION_DOWN"
	AMTSessionORExtensionUp    AMTEventCode = "SESSION_OR_EXTENSION_UP"
	AMTSessionORExtensionDown  AMTEventCode = "SESSION_OR_EXTENSION_DOWN"
	AMTSessionGapFill          AMTEventCode = "SESSION_GAP_FILL"
	AMTSessionGlobexGapFill    AMTEventCode = "SESSION_GLOBEX_GAP_FILL"
	AMTSessionHalfbackReached  AMTEventCode = "SESSION_HALFBACK_REACHED"
)

// Overnight Events (futures only)
const (
	AMTONAsiaOpen  AMTEventCode = "ON_ASIA_OPEN"
	AMTONAsiaClose AMTEventCode = "ON_ASIA_CLOSE"
	AMTONEUOpen    AMTEventCode = "ON_EU_OPEN"
	AMTONEUClose   AMTEventCode = "ON_EU_CLOSE"
	AMTONNewHigh   AMTEventCode = "ON_NEW_HIGH"
	AMTONNewLow    AMTEventCode = "ON_NEW_LOW"
)

// OptionsScreenerRequest filters options strategy data from Wheel Screener, LEAPS Screener, or Option Screener.
type OptionsScreenerRequest struct {
	Strategy    string            `json:"strategy"`
	ExtraParams map[string]string `json:"-"`
}

// OptionsScreenerResponse holds paginated options strategy rows.
type OptionsScreenerResponse struct {
	Data     []map[string]any `json:"data"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

// APIError represents an API response error.
type APIError struct {
	StatusCode      int
	Message         string
	SubscriptionEnd string
	RawBody         string
}

// Error returns a human-readable error string.
func (e *APIError) Error() string {
	if e == nil {
		return "api error"
	}

	statusText := ""
	if e.StatusCode > 0 {
		statusText = fmt.Sprintf("%d %s", e.StatusCode, http.StatusText(e.StatusCode))
	}

	switch {
	case statusText != "" && e.Message != "":
		return fmt.Sprintf("api error: %s: %s", statusText, e.Message)
	case e.Message != "":
		return fmt.Sprintf("api error: %s", e.Message)
	case statusText != "":
		return fmt.Sprintf("api error: %s", statusText)
	default:
		return "api error"
	}
}
