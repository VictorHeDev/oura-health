package main

import (
	"errors"
	"flag"
	"fmt"
	"time"
)

type fetchOptions struct {
	from      string
	to        string
	out       string
	tokenFile string
	force     bool
}

func runFetch(args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	opts := fetchOptions{
		to:        time.Now().Format(time.DateOnly),
		tokenFile: defaultTokenFile,
	}

	fs.StringVar(&opts.from, "from", "", "start date (YYYY-MM-DD), required")
	fs.StringVar(&opts.to, "to", opts.to, "end date (YYYY-MM-DD)")
	fs.StringVar(&opts.out, "out", "", "output directory, required")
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

	// TODO: load tokens, create run dir, fetch pages, write meta.json last.
	fmt.Printf("fetch %s..%s -> %s (token %s force=%t)\n", opts.from, opts.to, opts.out, opts.tokenFile, opts.force)
	return nil
}
