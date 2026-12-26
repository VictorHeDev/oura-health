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

type syncOptions struct {
	lookbackDays int
	to           string
	out          string
	tokenFile    string
	force        bool
}

func runSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	opts := syncOptions{
		lookbackDays: 7,
		to:           time.Now().Format(time.DateOnly),
		tokenFile:    defaultTokenFile,
	}

	fs.IntVar(&opts.lookbackDays, "lookback-days", opts.lookbackDays,
		"number of days to look back from --to (inclusive window start)")
	fs.StringVar(&opts.to, "to", opts.to, "end date (YYYY-MM-DD)")
	fs.StringVar(&opts.out, "out", "", "output directory for fetched run data, required")
	fs.StringVar(&opts.tokenFile, "token-file", opts.tokenFile, "path to OAuth token JSON")
	fs.BoolVar(&opts.force, "force", false, "overwrite an existing run directory")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if opts.out == "" {
		fs.Usage()
		return errors.New("missing required flags")
	}
	if opts.lookbackDays < 1 {
		return errors.New("--lookback-days must be >= 1")
	}
	end, err := time.Parse(time.DateOnly, opts.to)
	if err != nil {
		return fmt.Errorf("parse --to: %w", err)
	}
	start := end.AddDate(0, 0, -(opts.lookbackDays - 1)).Format(time.DateOnly)

	ctx := context.Background()
	runDir, err := fetchRun(ctx, fetchOptions{
		from:      start,
		to:        opts.to,
		out:       opts.out,
		tokenFile: opts.tokenFile,
		force:     opts.force,
	})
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
