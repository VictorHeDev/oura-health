package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

	sleep, err := c.DailySleep("2026-12-05", "2026-12-06")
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

func TestGetReturnsErrorOnNon200(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"detail":"slow down"}`))
	})

	_, err := c.DailySleep("2026-12-05", "2026-12-06")
	if err == nil {
		t.Fatal("DailySleep() error = nil, want an error for HTTP 429")
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("error = %q, want it to mention 429", err)
	}
}

func TestGetReturnsErrorOnBadJSON(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":`))
	})

	if _, err := c.DailySleep("2026-12-05", "2026-12-06"); err == nil {
		t.Fatal("DailySleep() error = nil, want a decode error")
	}
}
