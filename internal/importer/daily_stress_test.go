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

func TestImportDailyStressValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing id", body: `{"data":[{"day":"2024-01-01"}]}`, want: "missing id"},
		{name: "missing day", body: `{"data":[{"id":"test-stress"}]}`, want: "missing day"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runDir := t.TempDir()
			writeJSON(t, filepath.Join(runDir, "daily_stress", "000.json"), tt.body)
			if _, err := ImportDailyStress(t.Context(), nil, runDir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ImportDailyStress() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportDailyStress(t *testing.T) {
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
CREATE TEMP TABLE daily_stress (
    id text PRIMARY KEY,
    day date NOT NULL,
    raw jsonb NOT NULL
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	path := filepath.Join(runDir, "daily_stress", "000.json")
	writeJSON(t, path, `{"data":[
		{
			"id":"test-stress-1",
			"day":"2024-01-01",
			"day_summary":"stressful",
			"recovery_high":null,
			"stress_high":2520,
			"extra":"discarded"
		},
		{"id":"test-stress-2","day":"2024-01-02","day_summary":null,"extra":"discarded"}
	]}`)

	for range 2 {
		counts, err := ImportRun(ctx, conn, runDir)
		if err != nil || counts["daily_stress"] != 2 {
			t.Fatalf("ImportRun() = %v, %v; want daily_stress count 2", counts, err)
		}
	}
	var count int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM daily_stress").Scan(&count); err != nil || count != 2 {
		t.Fatalf("daily stress count = %d, error = %v; want 2, nil", count, err)
	}
	var day string
	var matches bool
	const query = "SELECT day::text, raw = $2::jsonb FROM daily_stress WHERE id = $1"
	wantRaw := `{"id":"test-stress-1","day":"2024-01-01","day_summary":"stressful",
		"recovery_high":null,"stress_high":2520}`
	if err := conn.QueryRow(ctx, query, "test-stress-1", wantRaw).Scan(&day, &matches); err != nil ||
		day != "2024-01-01" || !matches {
		t.Fatalf("daily stress day = %q, filtered record matches = %t, error = %v", day, matches, err)
	}
	wantRaw = `{"id":"test-stress-2","day":"2024-01-02","day_summary":null}`
	if err := conn.QueryRow(ctx, query, "test-stress-2", wantRaw).Scan(&day, &matches); err != nil || !matches {
		t.Fatalf("record with missing fields matches = %t, error = %v", matches, err)
	}

	writeJSON(t, path, `{"data":[
		{
			"id":"test-stress-1",
			"day":"2024-01-03",
			"day_summary":"normal",
			"recovery_high":300,
			"stress_high":null
		}
	]}`)
	if count, err := ImportDailyStress(ctx, conn, runDir); err != nil || count != 1 {
		t.Fatalf("ImportDailyStress() update = %d, %v; want count 1", count, err)
	}
	wantRaw = `{"id":"test-stress-1","day":"2024-01-03","day_summary":"normal","recovery_high":300,"stress_high":null}`
	if err := conn.QueryRow(ctx, query, "test-stress-1", wantRaw).Scan(&day, &matches); err != nil ||
		day != "2024-01-03" || !matches {
		t.Fatalf("updated day = %q, filtered record matches = %t, error = %v", day, matches, err)
	}
}
