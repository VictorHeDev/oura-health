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

type backfillOptions struct {
	from      string
	to        string
	out       string
	tokenFile string
	force     bool
}

func runBackfill(args []string) error {
	fs := flag.NewFlagSet("backfill", flag.ContinueOnError)
	opts := backfillOptions{
		to:        time.Now().Format(time.DateOnly),
		tokenFile: defaultTokenFile,
	}

	fs.StringVar(&opts.from, "from", "", "start date (YYYY-MM-DD), required")
	fs.StringVar(&opts.to, "to", opts.to, "end date (YYYY-MM-DD)")
	fs.StringVar(&opts.out, "out", "", "output directory for fetched run data, required")
	fs.StringVar(&opts.tokenFile, "token-file", opts.tokenFile, "path to OAuth token JSON")
	fs.BoolVar(&opts.force, "force", false, "overwrite an existing run directory")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if opts.from == "" || opts.out == "" {
		fs.Usage()
		return errors.New("missing required flags")
	}
	if _, err := time.Parse(time.DateOnly, opts.from); err != nil {
		return fmt.Errorf("parse --from: %w", err)
	}
	if _, err := time.Parse(time.DateOnly, opts.to); err != nil {
		return fmt.Errorf("parse --to: %w", err)
	}

	ctx := context.Background()
	runDir, err := fetchRun(ctx, fetchOptions{
		from:      opts.from,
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
