package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/VictorHeDev/oura-health/internal/db"
)

func TestImportVO2MaxEmptyWindow(t *testing.T) {
	runDir := t.TempDir()
	writeJSON(t, filepath.Join(runDir, "vO2_max", "000.json"), `{"data":[]}`)
	count, err := ImportVO2Max(t.Context(), nil, runDir)
	if err != nil || count != 0 {
		t.Fatalf("ImportVO2Max() = %d, %v; want 0, nil", count, err)
	}
}

func TestImportVO2MaxFilteringAndRepeat(t *testing.T) {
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
CREATE TEMP TABLE vo2_max (
    id text PRIMARY KEY,
    day date NOT NULL,
    raw jsonb NOT NULL
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	writeJSON(t, filepath.Join(runDir, "vO2_max", "000.json"), `{"data":[
		{"id":"synthetic-vo2-1","day":"2026-12-01","timestamp":"2026-12-01T09:00:00Z","vo2_max":42.5,"extra":"discard"}
	]}`)
	for range 2 {
		count, err := ImportVO2Max(ctx, conn, runDir)
		if err != nil || count != 1 {
			t.Fatalf("ImportVO2Max() = %d, %v; want 1, nil", count, err)
		}
	}

	var day string
	var matches bool
	wantRaw := `{"id":"synthetic-vo2-1","day":"2026-12-01","timestamp":"2026-12-01T09:00:00Z","vo2_max":42.5}`
	err = conn.QueryRow(ctx, `
SELECT day::text, raw = $2::jsonb FROM vo2_max WHERE id = $1
`, "synthetic-vo2-1", wantRaw).Scan(&day, &matches)
	if err != nil || day != "2026-12-01" || !matches {
		t.Fatalf("stored VO2 max day = %q, filtered record matches = %t, error = %v", day, matches, err)
	}
}
