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
)

func TestSelectedWorkoutFields(t *testing.T) {
	raw := json.RawMessage(`{
		"id":"test-workout-1",
		"day":"2026-12-01",
		"activity":"running",
		"start_datetime":"2026-12-01T09:00:00+00:00",
		"end_datetime":"2026-12-01T09:30:00+00:00",
		"intensity":"moderate",
		"source":"manual",
		"calories":220,
		"distance":5000,
		"label":"private free text",
		"unselected":"omit"
	}`)

	got, err := selectedWorkoutFields(raw)
	if err != nil {
		t.Fatalf("selectedWorkoutFields() error = %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(got, &fields); err != nil {
		t.Fatalf("decode selected fields: %v", err)
	}
	if _, ok := fields["label"]; ok {
		t.Fatal("selected fields contain free-text label")
	}
	if _, ok := fields["unselected"]; ok {
		t.Fatal("selected fields contain an unselected field")
	}
	for _, name := range workoutFields {
		if _, ok := fields[name]; !ok {
			t.Errorf("selected fields omit %q", name)
		}
	}
}

func TestImportWorkoutsValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing id", body: `{"data":[{"day":"2026-12-01"}]}`, want: "missing id"},
		{name: "missing day", body: `{"data":[{"id":"test-workout"}]}`, want: "missing day"},
		{name: "malformed item", body: `{"data":[null]}`, want: "missing id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runDir := t.TempDir()
			writeJSON(t, filepath.Join(runDir, "workout", "000.json"), tt.body)
			_, err := ImportWorkouts(t.Context(), nil, runDir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ImportWorkouts() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportWorkoutsRepeatAndDateFilter(t *testing.T) {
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
CREATE TEMP TABLE workouts (
    id text PRIMARY KEY,
    day date NOT NULL,
    raw jsonb NOT NULL
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	writeJSON(t, filepath.Join(runDir, "workout", "000.json"), `{"data":[
		{
			"id":"test-workout-1","day":"2026-12-01","activity":"running",
			"intensity":"moderate","calories":220,"distance":5000,"label":"omit me"
		},
		{"id":"test-workout-2","day":"2026-12-03","activity":"cycling","source":"manual"}
	]}`)

	for range 2 {
		counts, err := ImportRun(ctx, conn, runDir)
		if err != nil || counts["workout"] != 2 {
			t.Fatalf("ImportRun() = %v, %v; want workout count 2", counts, err)
		}
	}

	var total, filtered int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM workouts").Scan(&total); err != nil || total != 2 {
		t.Fatalf("workout count = %d, error = %v; want 2, nil", total, err)
	}
	err = conn.QueryRow(ctx, `
SELECT count(*) FROM workouts WHERE day BETWEEN $1 AND $2
`, "2026-12-02", "2026-12-04").Scan(&filtered)
	if err != nil || filtered != 1 {
		t.Fatalf("filtered workout count = %d, error = %v; want 1, nil", filtered, err)
	}

	var hasLabel bool
	err = conn.QueryRow(ctx, `
SELECT raw ? 'label' FROM workouts WHERE id = $1
`, "test-workout-1").Scan(&hasLabel)
	if err != nil || hasLabel {
		t.Fatalf("stored workout label present = %t, error = %v", hasLabel, err)
	}
}
