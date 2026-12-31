package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if opts.statusOnly {
		fmt.Printf("sync started: %s through %s\n", opts.from, opts.to)
	}
	runDir, err := fetchRun(ctx, opts)
	if err != nil {
		return err
	}
	if opts.statusOnly {
		fmt.Printf("sync fetched: run=%s\n", filepath.Base(runDir))
	} else {
		fmt.Fprintln(os.Stderr, runDir)
	}

	config.LoadEnv()
	conn, err := db.Open(ctx, db.DatabaseURL())
	if err != nil {
		if opts.statusOnly {
			return errors.New("sync failed: connect to PostgreSQL")
		}
		return err
	}
	defer conn.Close(ctx)

	counts, err := importer.ImportRun(ctx, conn, runDir)
	if err != nil {
		if opts.statusOnly {
			return errors.New("sync failed: import saved run")
		}
		return err
	}
	if opts.statusOnly {
		fmt.Println("sync succeeded")
	} else {
		printImportCounts(runDir, counts)
	}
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
	fs.BoolVar(&opts.statusOnly, "status-only", false, "report only operational status")

	if err := parseResourceFlags(fs, &opts, args, true); err != nil {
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
