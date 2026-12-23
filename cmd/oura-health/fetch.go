package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/VictorHeDev/oura-health/internal/auth"
	"github.com/VictorHeDev/oura-health/internal/client"
	"github.com/VictorHeDev/oura-health/internal/config"
)

type fetchOptions struct {
	from      string
	to        string
	out       string
	tokenFile string
	force     bool
}

type runMeta struct {
	Version   int               `json:"version"`
	From      string            `json:"from"`
	To        string            `json:"to"`
	FetchedAt string            `json:"fetched_at"`
	Resources map[string]runRes `json:"resources"`
}

type runRes struct {
	Pages int `json:"pages"`
}

func runFetch(args []string) error {
	opts, err := parseFetchArgs(args)
	if err != nil {
		return err
	}

	finalDir, err := fetchRun(context.Background(), opts)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, finalDir)
	return nil
}

func parseFetchArgs(args []string) (fetchOptions, error) {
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
		return opts, err
	}
	if opts.from == "" || opts.out == "" {
		fs.Usage()
		return opts, errors.New("missing required flags")
	}
	if _, err := time.Parse(time.DateOnly, opts.from); err != nil {
		return opts, fmt.Errorf("parse --from: %w", err)
	}
	if _, err := time.Parse(time.DateOnly, opts.to); err != nil {
		return opts, fmt.Errorf("parse --to: %w", err)
	}
	return opts, nil
}

func fetchRun(ctx context.Context, opts fetchOptions) (string, error) {
	config.LoadEnv()

	tokens, err := auth.Load(opts.tokenFile)
	if err != nil {
		return "", fmt.Errorf("load tokens: %w", err)
	}

	if tokens.Expired() {
		fmt.Fprintln(os.Stderr, "Access token expired, refreshing...")
		if err := tokens.Refresh(ctx, config.GetClientID(), config.GetClientSecret()); err != nil {
			return "", fmt.Errorf("refresh token: %w", err)
		}
		if err := tokens.Save(opts.tokenFile); err != nil {
			return "", fmt.Errorf("save tokens: %w", err)
		}
	}

	if err := os.MkdirAll(opts.out, 0o755); err != nil {
		return "", fmt.Errorf("create output dir: %w", err)
	}

	tmpDir, err := os.MkdirTemp(opts.out, ".tmp-")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	oura := client.NewOuraClient(tokens.AccessToken)
	resources := []string{"daily_sleep", "daily_activity", "daily_readiness"}
	meta := runMeta{
		Version:   1,
		From:      opts.from,
		To:        opts.to,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Resources: make(map[string]runRes, len(resources)),
	}

	for _, resource := range resources {
		dir := filepath.Join(tmpDir, resource)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("create %s dir: %w", resource, err)
		}

		page := 0
		err := oura.WalkPages(ctx, resource, opts.from, opts.to, func(body []byte) error {
			name := fmt.Sprintf("%03d.json", page)
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, body, 0o600); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
			fmt.Fprintf(os.Stderr, "%s %s\n", resource, name)
			page++
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("fetch %s: %w", resource, err)
		}
		meta.Resources[resource] = runRes{Pages: page}
	}

	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode meta: %w", err)
	}
	metaBytes = append(metaBytes, '\n')
	if err := os.WriteFile(filepath.Join(tmpDir, "meta.json"), metaBytes, 0o600); err != nil {
		return "", fmt.Errorf("write meta: %w", err)
	}

	runName := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	finalDir := filepath.Join(opts.out, runName)
	if _, err := os.Stat(finalDir); err == nil {
		if !opts.force {
			return "", fmt.Errorf("run directory already exists: %s (use --force to overwrite)", finalDir)
		}
		if err := os.RemoveAll(finalDir); err != nil {
			return "", fmt.Errorf("remove existing run directory: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat run directory: %w", err)
	}

	if err := os.Rename(tmpDir, finalDir); err != nil {
		return "", fmt.Errorf("finalize run directory: %w", err)
	}
	success = true

	return finalDir, nil
}
