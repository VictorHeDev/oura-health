package db

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestDailyTablesExist(t *testing.T) {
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

	tables := []string{"daily_sleep", "daily_activity", "daily_readiness"}
	for _, table := range tables {
		var regclass *string
		query := "SELECT to_regclass('public." + table + "')::text"
		if err := conn.QueryRow(ctx, query).Scan(&regclass); err != nil {
			t.Fatalf("query %s table: %v", table, err)
		}
		if regclass == nil || *regclass != table {
			t.Fatalf("%s table = %v, want %s", table, regclass, table)
		}

		var count int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("count %s rows: %v", table, err)
		}
		if count < 0 {
			t.Fatalf("%s count = %d, want >= 0", table, count)
		}
	}
}
