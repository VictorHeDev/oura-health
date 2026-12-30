package client

import (
	"net/http"
	"testing"
)

func TestWalkHeartRatePagesUsesInclusiveDateWindowAndPagination(t *testing.T) {
	var calls int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		query := r.URL.Query()
		if got := query.Get("start_datetime"); got != "2026-12-05T00:00:00Z" {
			t.Errorf("start_datetime = %q", got)
		}
		if got := query.Get("end_datetime"); got != "2026-12-07T00:00:00Z" {
			t.Errorf("end_datetime = %q", got)
		}
		if query.Has("start_date") || query.Has("end_date") {
			t.Errorf("heartrate request used date parameters: %v", query)
		}
		switch query.Get("next_token") {
		case "":
			_, _ = w.Write([]byte(`{"data":[{"timestamp":"2026-12-05T12:00:00Z",` +
				`"source":"awake","bpm":65}],"next_token":"page2"}`))
		case "page2":
			_, _ = w.Write([]byte(`{"data":[],"next_token":""}`))
		default:
			t.Errorf("unexpected next_token %q", query.Get("next_token"))
		}
	})

	var pages int
	if err := c.WalkPages(t.Context(), "heartrate", "2026-12-05", "2026-12-06", func([]byte) error {
		pages++
		return nil
	}); err != nil {
		t.Fatalf("WalkPages() error = %v", err)
	}
	if calls != 2 || pages != 2 {
		t.Fatalf("calls = %d, pages = %d; want 2 each", calls, pages)
	}
}

func TestWalkHeartRateRejectsMalformedDateRange(t *testing.T) {
	c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid date range made an HTTP request")
	})
	err := c.WalkPages(t.Context(), "heartrate", "not-a-date", "2026-12-06", func([]byte) error {
		return nil
	})
	if err == nil {
		t.Fatal("WalkPages() error = nil, want invalid date range error")
	}
}
