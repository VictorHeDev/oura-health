package importer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VictorHeDev/oura-health/internal/db"
	"github.com/jackc/pgx/v5"
)

func TestStripSleepPeriodFields(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "removes target fields and preserves unknown values and precision",
			raw: `{"ring_id":"private","low_battery_alert":true,` +
				`"duration":12345678901234567890.123456789,"extra":{"value":null}}`,
			want: `{"duration":12345678901234567890.123456789,"extra":{"value":null}}`,
		},
		{
			name: "preserves null and absent distinction",
			raw:  `{"ring_id":null,"extra":null}`,
			want: `{"extra":null}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := stripSleepPeriodFields(json.RawMessage(tt.raw))
			if err != nil {
				t.Fatalf("stripSleepPeriodFields() error = %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("stripSleepPeriodFields() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestImportSleepPeriodsValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing id", body: `{"data":[{"day":"2024-01-01"}]}`, want: "missing id"},
		{name: "null id", body: `{"data":[{"id":null,"day":"2024-01-01"}]}`, want: "missing id"},
		{name: "empty id", body: `{"data":[{"id":"","day":"2024-01-01"}]}`, want: "missing id"},
		{name: "missing day", body: `{"data":[{"id":"test-period"}]}`, want: "missing day"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runDir := t.TempDir()
			writeJSON(t, filepath.Join(runDir, "sleep", "000.json"), tt.body)
			_, err := ImportSleepPeriods(t.Context(), nil, runDir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ImportSleepPeriods() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportSleepPeriods(t *testing.T) {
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
CREATE TEMP TABLE sleep_periods (
    id text PRIMARY KEY,
    day date NOT NULL,
    raw jsonb NOT NULL
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	path := filepath.Join(runDir, "sleep", "000.json")
	originalPage := `{"data":[
		{"id":"test-period-1","day":"2024-01-01","total_sleep_duration":100,"ring_id":"fixture-device"},
		{"id":"test-period-2","day":"2024-01-01","total_sleep_duration":50}
	]}`
	writeJSON(t, path, originalPage)
	for range 2 {
		counts, err := ImportRun(ctx, conn, runDir)
		if err != nil || counts["sleep"] != 2 {
			t.Fatalf("ImportRun() = %v, %v; want sleep count 2", counts, err)
		}
	}
	var count int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM sleep_periods").Scan(&count); err != nil || count != 2 {
		t.Fatalf("sleep period count = %d, error = %v; want 2, nil", count, err)
	}
	savedPage, err := os.ReadFile(path)
	if err != nil || string(savedPage) != originalPage {
		t.Fatalf("saved page changed after import: error = %v", err)
	}

	writeJSON(t, path, `{"data":[
		{"id":"test-period-1","day":"2024-01-02","total_sleep_duration":120,
		 "extra":"preserved","ring_id":"fixture-device","low_battery_alert":false}
	]}`)
	if _, err := ImportSleepPeriods(ctx, conn, runDir); err != nil {
		t.Fatalf("ImportSleepPeriods() update: %v", err)
	}
	var day, extra string
	var duration int
	var hasExcludedField bool
	err = conn.QueryRow(ctx, `
SELECT day::text, (raw->>'total_sleep_duration')::int, raw->>'extra',
       raw ? 'ring_id' OR raw ? 'low_battery_alert'
FROM sleep_periods WHERE id = $1`, "test-period-1").Scan(&day, &duration, &extra, &hasExcludedField)
	if err != nil || day != "2024-01-02" || duration != 120 || extra != "preserved" {
		t.Fatalf("updated period = %q, %d, %q; error = %v", day, duration, extra, err)
	}
	if hasExcludedField {
		t.Fatal("stored sleep period contains an excluded field")
	}
}

func TestImportRunSynthesizedDirectory(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := db.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close(ctx)

	ids := []string{"test-sleep-1", "test-activity-1", "test-readiness-1"}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = conn.Exec(cleanupCtx, "DELETE FROM daily_sleep WHERE id = $1", ids[0])
		_, _ = conn.Exec(cleanupCtx, "DELETE FROM daily_activity WHERE id = $1", ids[1])
		_, _ = conn.Exec(cleanupCtx, "DELETE FROM daily_readiness WHERE id = $1", ids[2])
	})
	for i, table := range []string{"daily_sleep", "daily_activity", "daily_readiness"} {
		if _, err := conn.Exec(ctx, "DELETE FROM "+table+" WHERE id = $1", ids[i]); err != nil {
			t.Fatalf("cleanup %s: %v", table, err)
		}
	}

	runDir := t.TempDir()
	writeJSON(t, filepath.Join(runDir, "daily_sleep", "000.json"), `{
  "data": [
    {
      "id": "test-sleep-1",
      "day": "2024-01-01",
      "score": 85,
      "timestamp": "2024-01-01T00:00:00+00:00",
      "contributors": {"deep_sleep": 70, "efficiency": 90}
    }
  ],
  "next_token": null
}`)
	writeJSON(t, filepath.Join(runDir, "daily_activity", "000.json"), `{
  "data": [
    {
      "id": "test-activity-1",
      "day": "2024-01-01",
      "score": 90,
      "steps": 12345,
      "active_calories": 500,
      "total_calories": 2500,
      "target_calories": 600,
      "target_meters": 8000,
      "meters_to_target": 0,
      "sedentary_time": 30000,
      "low_activity_time": 1000,
      "medium_activity_time": 2000,
      "high_activity_time": 3000,
      "timestamp": "2024-01-01T00:00:00+00:00"
    }
  ],
  "next_token": null
}`)
	writeJSON(t, filepath.Join(runDir, "daily_readiness", "000.json"), `{
  "data": [
    {
      "id": "test-readiness-1",
      "day": "2024-01-01",
      "score": 88,
      "temperature_deviation": 0.1,
      "temperature_trend_deviation": -0.2,
      "timestamp": "2024-01-01T00:00:00+00:00",
      "contributors": {"resting_heart_rate": 80}
    }
  ],
  "next_token": null
}`)

	counts, err := ImportRun(ctx, conn, runDir)
	if err != nil {
		t.Fatalf("ImportRun() error = %v", err)
	}
	wantCounts := map[string]int{
		"daily_sleep":     1,
		"daily_activity":  1,
		"daily_readiness": 1,
	}
	for name, want := range wantCounts {
		if counts[name] != want {
			t.Fatalf("counts[%q] = %d, want %d", name, counts[name], want)
		}
	}

	assertCount(t, ctx, conn, "daily_sleep", "test-sleep-1", 1)
	assertCount(t, ctx, conn, "daily_activity", "test-activity-1", 1)
	assertCount(t, ctx, conn, "daily_readiness", "test-readiness-1", 1)

	var score int
	if err := conn.QueryRow(ctx, "SELECT score FROM daily_sleep WHERE id = $1", "test-sleep-1").Scan(&score); err != nil {
		t.Fatalf("query daily_sleep score: %v", err)
	}
	if score != 85 {
		t.Fatalf("daily_sleep score = %d, want 85", score)
	}

	var steps int
	stepsRow := conn.QueryRow(ctx, "SELECT steps FROM daily_activity WHERE id = $1", "test-activity-1")
	if err := stepsRow.Scan(&steps); err != nil {
		t.Fatalf("query daily_activity steps: %v", err)
	}
	if steps != 12345 {
		t.Fatalf("daily_activity steps = %d, want 12345", steps)
	}

	var temp float64
	tempRow := conn.QueryRow(ctx, "SELECT temperature_deviation FROM daily_readiness WHERE id = $1", "test-readiness-1")
	if err := tempRow.Scan(&temp); err != nil {
		t.Fatalf("query daily_readiness temperature_deviation: %v", err)
	}
	if temp != 0.1 {
		t.Fatalf("daily_readiness temperature_deviation = %v, want 0.1", temp)
	}

	counts, err = ImportRun(ctx, conn, runDir)
	if err != nil {
		t.Fatalf("ImportRun() second pass error = %v", err)
	}
	for name, want := range wantCounts {
		if counts[name] != want {
			t.Fatalf("second pass counts[%q] = %d, want %d", name, counts[name], want)
		}
	}
	assertCount(t, ctx, conn, "daily_sleep", "test-sleep-1", 1)
	assertCount(t, ctx, conn, "daily_activity", "test-activity-1", 1)
	assertCount(t, ctx, conn, "daily_readiness", "test-readiness-1", 1)
}

func writeJSON(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func assertCount(t *testing.T, ctx context.Context, conn *pgx.Conn, table, id string, want int) {
	t.Helper()
	var got int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE id = $1", id).Scan(&got); err != nil {
		t.Fatalf("count %s %s: %v", table, id, err)
	}
	if got != want {
		t.Fatalf("%s count for %s = %d, want %d", table, id, got, want)
	}
}
