package db

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestDailySleepTableExists(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close(ctx)

	var regclass *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('public.daily_sleep')::text").Scan(&regclass); err != nil {
		t.Fatalf("query daily_sleep table: %v", err)
	}
	if regclass == nil || *regclass != "daily_sleep" {
		t.Fatalf("daily_sleep table = %v, want daily_sleep", regclass)
	}

	var count int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM daily_sleep").Scan(&count); err != nil {
		t.Fatalf("count daily_sleep rows: %v", err)
	}
	if count < 0 {
		t.Fatalf("count = %d, want >= 0", count)
	}
}
