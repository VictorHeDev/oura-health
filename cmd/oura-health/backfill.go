package main

import (
	"context"
	"fmt"
	"os"

	"github.com/VictorHeDev/oura-health/internal/config"
	"github.com/VictorHeDev/oura-health/internal/db"
	"github.com/VictorHeDev/oura-health/internal/importer"
)

func runBackfill(args []string) error {
	opts, err := parseBackfillArgs(args)
	if err != nil {
		return err
	}

	ctx := context.Background()
	runDir, err := fetchRun(ctx, opts)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, runDir)

	config.LoadEnv()
	conn, err := db.Open(ctx, db.DatabaseURL())
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	counts, err := importer.ImportRun(ctx, conn, runDir)
	if err != nil {
		return err
	}
	printImportCounts(runDir, counts)
	return nil
}

func parseBackfillArgs(args []string) (fetchOptions, error) {
	return parseDateRangeArgs("backfill", args)
}
