package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/VictorHeDev/oura-health/internal/auth"
	"github.com/VictorHeDev/oura-health/internal/client"
	"github.com/VictorHeDev/oura-health/internal/config"
	"github.com/VictorHeDev/oura-health/internal/ourahttp"
)

type fetchOptions struct {
	from       string
	to         string
	out        string
	tokenFile  string
	force      bool
	statusOnly bool
	resources  []string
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
	opts, err := parseDateRangeArgs("fetch", args)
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

func fetchRun(ctx context.Context, opts fetchOptions) (_ string, fetchErr error) {
	stage := "load tokens"
	if opts.statusOnly {
		// Errors from HTTP, JSON and the filesystem may contain private values.
		defer func() {
			if fetchErr == nil {
				return
			}
			var status ourahttp.StatusError
			switch {
			case !errors.As(fetchErr, &status):
				fetchErr = fmt.Errorf("sync failed: %s", stage)
			case int(status) == http.StatusTooManyRequests:
				fetchErr = fmt.Errorf("sync failed: %s (rate limited, HTTP 429)", stage)
			default:
				fetchErr = fmt.Errorf("sync failed: %s (HTTP %d)", stage, int(status))
			}
		}()
	}
	config.LoadEnv()

	tokens, err := auth.Load(opts.tokenFile)
	if err != nil {
		return "", fmt.Errorf("load tokens: %w", err)
	}

	if tokens.Expired() {
		stage = "refresh token"
		if !opts.statusOnly {
			fmt.Fprintln(os.Stderr, "Access token expired, refreshing...")
		}
		if err := tokens.Refresh(ctx, config.GetClientID(), config.GetClientSecret()); err != nil {
			return "", fmt.Errorf("refresh token: %w", err)
		}
		stage = "save refreshed tokens"
		if err := tokens.Save(opts.tokenFile); err != nil {
			return "", fmt.Errorf("save tokens: %w", err)
		}
	}

	stage = "prepare saved pages directory"
	if err := os.MkdirAll(opts.out, 0o700); err != nil {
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
	resources := opts.resources
	meta := runMeta{
		Version:   1,
		From:      opts.from,
		To:        opts.to,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Resources: make(map[string]runRes, len(resources)),
	}

	for _, resource := range resources {
		stage = "save pages for " + resource
		dir := filepath.Join(tmpDir, resource)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create %s dir: %w", resource, err)
		}

		page := 0
		stage = "fetch " + resource
		err := oura.WalkPages(ctx, resource, opts.from, opts.to, func(body []byte) error {
			name := fmt.Sprintf("%03d.json", page)
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, body, 0o600); err != nil {
				stage = "save pages for " + resource
				return fmt.Errorf("write %s: %w", path, err)
			}
			if !opts.statusOnly {
				fmt.Fprintf(os.Stderr, "%s %s\n", resource, name)
			}
			page++
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("fetch %s: %w", resource, err)
		}
		meta.Resources[resource] = runRes{Pages: page}
	}

	stage = "finalize saved run"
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
