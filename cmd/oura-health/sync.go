package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/VictorHeDev/oura-health/internal/config"
	"github.com/VictorHeDev/oura-health/internal/db"
	"github.com/VictorHeDev/oura-health/internal/importer"
)

func runSync(args []string) error {
	opts, err := parseSyncArgs(args)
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

func parseSyncArgs(args []string) (fetchOptions, error) {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	opts := fetchOptions{
		to:        time.Now().Format(time.DateOnly),
		tokenFile: defaultTokenFile,
	}
	lookbackDays := 7

	fs.IntVar(&lookbackDays, "lookback-days", lookbackDays,
		"number of days to look back from --to (inclusive window start)")
	fs.StringVar(&opts.to, "to", opts.to, "end date (YYYY-MM-DD)")
	fs.StringVar(&opts.out, "out", "", "output directory for fetched run data, required")
	fs.StringVar(&opts.tokenFile, "token-file", opts.tokenFile, "path to OAuth token JSON")
	fs.BoolVar(&opts.force, "force", false, "overwrite an existing run directory")

	resources, rest := splitResourceArgs(args)
	var err error
	opts.resources, err = parseResources(resources)
	if err != nil {
		return opts, err
	}
	if err := fs.Parse(rest); err != nil {
		return opts, err
	}
	if opts.out == "" {
		fs.Usage()
		return opts, errors.New("missing required flags")
	}
	if lookbackDays < 1 {
		return opts, errors.New("--lookback-days must be >= 1")
	}
	end, err := time.Parse(time.DateOnly, opts.to)
	if err != nil {
		return opts, fmt.Errorf("parse --to: %w", err)
	}
	opts.from = end.AddDate(0, 0, -(lookbackDays - 1)).Format(time.DateOnly)
	return opts, nil
}
