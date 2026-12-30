package importer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VictorHeDev/oura-health/internal/db"
)

func TestImportHeartRateValidation(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		want  string
		avoid string
	}{
		{name: "missing timestamp", body: `{"data":[{"source":"awake","bpm":65}]}`, want: "invalid timestamp"},
		{
			name:  "malformed timestamp",
			body:  `{"data":[{"timestamp":"synthetic-private-marker","source":"awake","bpm":65}]}`,
			want:  "invalid timestamp",
			avoid: "synthetic-private-marker",
		},
		{name: "missing source", body: `{"data":[{"timestamp":"2026-12-05T12:00:00Z","bpm":65}]}`, want: "missing source"},
		{
			name: "invalid bpm",
			body: `{"data":[{"timestamp":"2026-12-05T12:00:00Z","source":"awake","bpm":0}]}`,
			want: "invalid bpm",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runDir := t.TempDir()
			writeJSON(t, filepath.Join(runDir, "heartrate", "000.json"), tt.body)
			_, err := ImportHeartRate(t.Context(), nil, runDir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ImportHeartRate() error = %v, want %q", err, tt.want)
			}
			if tt.avoid != "" && strings.Contains(err.Error(), tt.avoid) {
				t.Fatalf("ImportHeartRate() error contains the malformed timestamp: %v", err)
			}
		})
	}
}

func TestImportHeartRateIdentityAndFieldRetention(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	conn, err := db.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `
CREATE TEMP TABLE heartrate (
    timestamp timestamptz NOT NULL,
    source text NOT NULL,
    raw jsonb NOT NULL,
    PRIMARY KEY (timestamp, source)
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	path := filepath.Join(runDir, "heartrate", "000.json")
	writeJSON(t, path, `{"data":[
		{"timestamp":"2026-12-05T12:00:00Z","source":"awake","bpm":65,"timestamp_unix":1796472000,"extra":"discard"},
		{"timestamp":"2026-12-05T12:00:00Z","source":"sleep","bpm":55,"extra":"discard"}
	]}`)

	for range 2 {
		count, err := ImportHeartRate(ctx, conn, runDir)
		if err != nil || count != 2 {
			t.Fatalf("ImportHeartRate() = %d, %v; want 2, nil", count, err)
		}
	}
	var count int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM heartrate").Scan(&count); err != nil || count != 2 {
		t.Fatalf("heartrate count = %d, error = %v; want 2, nil", count, err)
	}

	writeJSON(t, path, `{"data":[{"timestamp":"2026-12-05T12:00:00Z","source":"awake","bpm":70,"extra":"discard"}]}`)
	if _, err := ImportHeartRate(ctx, conn, runDir); err != nil {
		t.Fatalf("ImportHeartRate() update: %v", err)
	}
	var raw string
	if err := conn.QueryRow(ctx, `
SELECT raw::text FROM heartrate
WHERE timestamp = $1 AND source = $2
`, "2026-12-05T12:00:00Z", "awake").Scan(&raw); err != nil {
		t.Fatalf("query heartrate: %v", err)
	}
	if !strings.Contains(raw, `"bpm": 70`) || strings.Contains(raw, "extra") ||
		strings.Contains(raw, "timestamp_unix") {
		t.Fatalf("imported raw sample = %s", raw)
	}
}
