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

func TestImportDailySpO2Validation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing id", body: `{"data":[{"day":"2024-01-01"}]}`, want: "missing id"},
		{name: "missing day", body: `{"data":[{"id":"test-spo2"}]}`, want: "missing day"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runDir := t.TempDir()
			writeJSON(t, filepath.Join(runDir, "daily_spo2", "000.json"), tt.body)
			_, err := ImportDailySpO2(t.Context(), nil, runDir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ImportDailySpO2() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportDailySpO2(t *testing.T) {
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
CREATE TEMP TABLE daily_spo2 (
    id text PRIMARY KEY,
    day date NOT NULL,
    spo2_percentage double precision,
    breathing_disturbance_index double precision,
    raw jsonb NOT NULL
)`); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	runDir := t.TempDir()
	path := filepath.Join(runDir, "daily_spo2", "000.json")
	body := `{"data":[
		{"id":"test-spo2-1","day":"2024-01-01",
		 "spo2_percentage":{"average":97.5,"status":null},
		 "breathing_disturbance_index":2.25,"extra":"discarded"},
		{"id":"test-spo2-2","day":"2024-01-02",
		 "spo2_percentage":null,"breathing_disturbance_index":null}
	]}`
	writeJSON(t, path, body)
	sourceBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read source page: %v", err)
	}
	for range 2 {
		count, err := ImportDailySpO2(ctx, conn, runDir)
		if err != nil || count != 2 {
			t.Fatalf("ImportDailySpO2() = %d, %v; want count 2", count, err)
		}
	}
	sourceAfter, err := os.ReadFile(path)
	if err != nil || string(sourceAfter) != string(sourceBefore) {
		t.Fatalf("source page changed: read error = %v", err)
	}

	var count int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM daily_spo2").Scan(&count); err != nil || count != 2 {
		t.Fatalf("daily_spo2 count = %d, error = %v; want 2, nil", count, err)
	}
	var stored json.RawMessage
	err = conn.QueryRow(ctx, "SELECT raw FROM daily_spo2 WHERE id = $1", "test-spo2-1").Scan(&stored)
	if err != nil {
		t.Fatalf("query filtered daily_spo2 raw: %v", err)
	}
	var filtered map[string]json.RawMessage
	if err := json.Unmarshal(stored, &filtered); err != nil {
		t.Fatalf("decode filtered daily_spo2 raw: %v", err)
	}
	var spo2Percentage map[string]json.RawMessage
	if err := json.Unmarshal(filtered["spo2_percentage"], &spo2Percentage); err != nil {
		t.Fatalf("decode nested spo2_percentage: %v", err)
	}
	if len(filtered) != 4 || filtered["id"] == nil || filtered["day"] == nil ||
		string(spo2Percentage["average"]) != "97.5" || string(spo2Percentage["status"]) != "null" ||
		string(filtered["breathing_disturbance_index"]) != "2.25" {
		t.Fatalf("filtered daily_spo2 raw = %s", stored)
	}
	if _, ok := filtered["extra"]; ok {
		t.Fatalf("filtered daily_spo2 raw retained extra key: %s", stored)
	}
	err = conn.QueryRow(ctx, "SELECT raw FROM daily_spo2 WHERE id = $1", "test-spo2-2").Scan(&stored)
	if err != nil {
		t.Fatalf("query nullable daily_spo2 raw: %v", err)
	}
	if err := json.Unmarshal(stored, &filtered); err != nil {
		t.Fatalf("decode nullable daily_spo2 raw: %v", err)
	}
	if string(filtered["spo2_percentage"]) != "null" || string(filtered["breathing_disturbance_index"]) != "null" {
		t.Fatalf("nullable daily_spo2 raw = %s", stored)
	}
}
