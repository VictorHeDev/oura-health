package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"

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

	counts, err := importer.ImportRun(ctx, conn, opts.run)
	if err != nil {
		return err
	}

	printImportCounts(opts.run, counts)
	return nil
}

func printImportCounts(runDir string, counts map[string]int) {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(os.Stderr, "imported %d %s rows from %s\n", counts[name], name, runDir)
	}
	if len(names) == 0 {
		fmt.Fprintf(os.Stderr, "no known resources found in %s\n", runDir)
	}
}
