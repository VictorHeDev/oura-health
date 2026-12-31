package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *OuraClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c := NewOuraClient("test-token")
	c.BaseURL = srv.URL
	return c
}

func TestDailySleepSendsHeadersAndDecodes(t *testing.T) {
	var gotAuth, gotUserAgent, gotStart, gotEnd string

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotUserAgent = r.Header.Get("User-Agent")
		gotStart = r.URL.Query().Get("start_date")
		gotEnd = r.URL.Query().Get("end_date")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"1","day":"2026-12-05","score":90},
			{"id":"2","day":"2026-12-06","score":null}
		]}`))
	})

	sleep, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06")
	if err != nil {
		t.Fatalf("DailySleep() error = %v", err)
	}

	if gotAuth != "Bearer test-token" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer test-token")
	}
	if gotUserAgent == "" {
		t.Error("User-Agent is empty; Oura rejects requests without it")
	}
	if gotStart != "2026-12-05" || gotEnd != "2026-12-06" {
		t.Errorf("date query = %q..%q, want 2026-12-05..2026-12-06", gotStart, gotEnd)
	}

	if len(sleep) != 2 {
		t.Fatalf("len(sleep) = %d, want 2", len(sleep))
	}
	if sleep[0].Score == nil || *sleep[0].Score != 90 {
		t.Errorf("sleep[0].Score = %v, want 90", sleep[0].Score)
	}
	if sleep[1].Score != nil {
		t.Errorf("sleep[1].Score = %v, want nil for a null score", *sleep[1].Score)
	}
}

func TestDailySleepFollowsNextToken(t *testing.T) {
	var calls int
	var tokens []string

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		token := r.URL.Query().Get("next_token")
		tokens = append(tokens, token)

		switch token {
		case "":
			_, _ = w.Write([]byte(`{"data":[{"id":"1","day":"2026-12-05","score":80}],"next_token":"page2"}`))
		case "page2":
			_, _ = w.Write([]byte(`{"data":[{"id":"2","day":"2026-12-06","score":81}],"next_token":""}`))
		default:
			t.Fatalf("unexpected next_token %q", token)
		}
	})

	sleep, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06")
	if err != nil {
		t.Fatalf("DailySleep() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if strings.Join(tokens, ",") != ",page2" {
		t.Fatalf("next_token sequence = %v, want [\"\" \"page2\"]", tokens)
	}
	if len(sleep) != 2 {
		t.Fatalf("len(sleep) = %d, want 2", len(sleep))
	}
	if sleep[0].ID != "1" || sleep[1].ID != "2" {
		t.Fatalf("ids = [%s %s], want [1 2] in page order", sleep[0].ID, sleep[1].ID)
	}
}

func TestGetReturnsErrorAfter429Retries(t *testing.T) {
	var calls int
	const sensitiveMarker = "synthetic-sensitive-response"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"detail":"synthetic-sensitive-response"}`))
	})
	c.sleep = func(context.Context, time.Duration) error { return nil }

	_, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06")
	if err == nil {
		t.Fatal("DailySleep() error = nil, want an error for HTTP 429")
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("error = %q, want it to mention 429", err)
	}
	if strings.Contains(err.Error(), sensitiveMarker) {
		t.Errorf("error = %q, must not include the response body", err)
	}
	if calls != 4 {
		t.Fatalf("calls = %d, want 4 (one attempt plus 3 retries)", calls)
	}
}

func TestGetDoesNotRetryNonRetryableStatus(t *testing.T) {
	var calls int
	const sensitiveMarker = "synthetic-sensitive-response"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail":"synthetic-sensitive-response"}`))
	})

	_, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06")
	if err == nil {
		t.Fatal("DailySleep() error = nil, want an error for HTTP 400")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("error = %q, want it to mention 400", err)
	}
	if strings.Contains(err.Error(), sensitiveMarker) {
		t.Errorf("error = %q, must not include the response body", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestGetReturnsErrorOnBadJSON(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":`))
	})

	if _, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06"); err == nil {
		t.Fatal("DailySleep() error = nil, want a decode error")
	}
}

func TestFetchPageRequiresDataArrayButAllowsEmptyArray(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
		ok   bool
	}{
		{name: "missing data", body: `{}`, ok: false},
		{name: "null data", body: `{"data":null}`, ok: false},
		{name: "object data", body: `{"data":{}}`, ok: false},
		{name: "empty array", body: `{"data":[]}`, ok: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			})
			_, _, err := c.fetchPage(t.Context(), "daily_sleep", nil)
			if (err == nil) != tt.ok {
				t.Fatalf("fetchPage() error = %v, want success %v", err, tt.ok)
			}
		})
	}
}

func TestWalkPagesWritesRawPagesInOrder(t *testing.T) {
	var tokens []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("next_token")
		tokens = append(tokens, token)

		switch token {
		case "":
			_, _ = w.Write([]byte(`{"data":[{"id":"1"}],"next_token":"page2"}`))
		case "page2":
			_, _ = w.Write([]byte(`{"data":[{"id":"2"}],"next_token":""}`))
		default:
			t.Fatalf("unexpected next_token %q", token)
		}
	})

	var pages [][]byte
	err := c.WalkPages(t.Context(), "daily_sleep", "2026-12-05", "2026-12-06", func(body []byte) error {
		pages = append(pages, append([]byte(nil), body...))
		return nil
	})
	if err != nil {
		t.Fatalf("WalkPages() error = %v", err)
	}
	if strings.Join(tokens, ",") != ",page2" {
		t.Fatalf("next_token sequence = %v, want [\"\" \"page2\"]", tokens)
	}
	if len(pages) != 2 {
		t.Fatalf("len(pages) = %d, want 2", len(pages))
	}
	want := []string{
		`{"data":[{"id":"1"}],"next_token":"page2"}`,
		`{"data":[{"id":"2"}],"next_token":""}`,
	}
	for i := range want {
		if string(pages[i]) != want[i] {
			t.Errorf("page %d = %s, want %s", i, pages[i], want[i])
		}
	}
}

func TestFetchPageRetriesOn429(t *testing.T) {
	var calls int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"detail":"slow down"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"1","day":"2026-12-05","score":80}],"next_token":""}`))
	})

	var waits []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}

	sleep, err := c.DailySleep(t.Context(), "2026-12-05", "2026-12-06")
	if err != nil {
		t.Fatalf("DailySleep() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if len(waits) != 1 || waits[0] != time.Second {
		t.Fatalf("waits = %v, want [1s]", waits)
	}
	if len(sleep) != 1 || sleep[0].ID != "1" {
		t.Fatalf("sleep = %+v, want one record", sleep)
	}
}

func TestFetchPageStopsWhenRetryAfterExceedsBudget(t *testing.T) {
	var calls int
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	c.sleep = func(context.Context, time.Duration) error {
		t.Fatal("sleep called for Retry-After beyond the retry budget")
		return nil
	}
	_, _, err := c.fetchPage(t.Context(), "daily_sleep", nil)
	if err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "retry budget") {
		t.Fatalf("fetchPage() error = %v, want safe-stop 429 error", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}
