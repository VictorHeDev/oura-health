package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/VictorHeDev/oura-health/internal/config"
	"github.com/VictorHeDev/oura-health/internal/db"
	"github.com/VictorHeDev/oura-health/internal/importer"
)

type importOptions struct {
	run string
}

func runImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	opts := importOptions{}
	fs.StringVar(&opts.run, "run", "", "path to a fetch run directory, required")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if opts.run == "" {
		fs.Usage()
		return errors.New("missing required flags")
	}
	if _, err := os.Stat(opts.run); err != nil {
		return fmt.Errorf("stat run directory: %w", err)
	}

	config.LoadEnv()
	ctx := context.Background()

	conn, err := db.Open(ctx, db.DatabaseURL())
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	count, err := importer.ImportDailySleep(ctx, conn, opts.run)
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "imported %d daily_sleep rows from %s\n", count, opts.run)
	return nil
}
