package db

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

const defaultDatabaseURL = "postgres://oura:oura@127.0.0.1:5432/oura_health?sslmode=disable"

func DatabaseURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}
	return defaultDatabaseURL
}

func Open(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	return conn, nil
}
