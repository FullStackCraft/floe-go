//go:build integration

package apiclient

import (
	"context"
	"os"
	"testing"
	"time"
)

// Integration tests for AMT JOY API endpoints.
//
// Run with:
//   FLOE_DATA_API_KEY=amtjoy_live_xxx go test -tags=integration ./apiclient/...
//
// Tests will skip gracefully if the API key is not provided.

func amtClient(t *testing.T) *ApiClient {
	t.Helper()
	key := os.Getenv("FLOE_DATA_API_KEY")
	if key == "" {
		t.Skip("FLOE_DATA_API_KEY not set")
	}
	return NewApiClient(key, nil)
}

func TestAMTSessionStats_Futures_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rows, err := client.GetAMTSessionStats(ctx, AMTRequest{
		Symbol:    "NQ",
		SessionID: "2025-03-10",
	})
	if err != nil {
		t.Fatalf("GetAMTSessionStats(NQ): %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least one row for NQ")
	}
	if rows[0].Symbol != "NQ" {
		t.Errorf("expected symbol NQ, got %s", rows[0].Symbol)
	}
	if rows[0].SessionData == nil {
		t.Error("session_data is nil")
	}
}

func TestAMTSessionStats_Stock_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rows, err := client.GetAMTSessionStats(ctx, AMTRequest{
		Symbol:    "SPY",
		SessionID: "2025-03-10",
	})
	if err != nil {
		t.Fatalf("GetAMTSessionStats(SPY): %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least one row for SPY")
	}
	if rows[0].Symbol != "SPY" {
		t.Errorf("expected symbol SPY, got %s", rows[0].Symbol)
	}
}

func TestAMTEvents_Futures_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rows, err := client.GetAMTEvents(ctx, AMTRequest{
		Symbol:    "NQ",
		SessionID: "2025-03-10",
	})
	if err != nil {
		t.Fatalf("GetAMTEvents(NQ): %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least one row for NQ")
	}
	if len(rows[0].Events) == 0 {
		t.Fatal("expected at least one event for NQ")
	}

	// Verify event structure
	event := rows[0].Events[0]
	if _, ok := event["event_code"]; !ok {
		t.Error("event missing event_code field")
	}
	if _, ok := event["event_category"]; !ok {
		t.Error("event missing event_category field")
	}
}

func TestAMTEvents_Stock_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rows, err := client.GetAMTEvents(ctx, AMTRequest{
		Symbol:    "SPY",
		SessionID: "2025-03-10",
	})
	if err != nil {
		t.Fatalf("GetAMTEvents(SPY): %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least one row for SPY")
	}

	// Stocks should not have overnight events
	for _, event := range rows[0].Events {
		cat, _ := event["event_category"].(string)
		if cat == string(AMTCategoryOvernight) {
			t.Errorf("stock SPY should not have overnight events, got category %s", cat)
		}
	}
}

func TestAMTSessionStats_InvalidSymbol_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rows, err := client.GetAMTSessionStats(ctx, AMTRequest{
		Symbol:    "ZZZZZ",
		SessionID: "2025-03-10",
	})
	if err != nil {
		t.Fatalf("GetAMTSessionStats(ZZZZZ): %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("expected 0 rows for invalid symbol, got %d", len(rows))
	}
}

func TestAMTEvents_InvalidSessionID_Integration(t *testing.T) {
	client := amtClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err := client.GetAMTEvents(ctx, AMTRequest{
		Symbol:    "NQ",
		SessionID: "not-a-date",
	})
	if err == nil {
		t.Error("expected error for invalid session_id, got nil")
	}
}
