package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"
)

var supportedResources = [...]string{
	"daily_sleep",
	"daily_activity",
	"daily_readiness",
	"sleep",
}

func selectResources(resource string, all bool) ([]string, error) {
	if all && resource != "" {
		return nil, fmt.Errorf("cannot choose 1 resource and --all")
	}
	if all {
		return append([]string(nil), supportedResources[:]...), nil
	}
	if resource == "" {
		return nil, fmt.Errorf("provide a resource or --all")
	}
	for _, supported := range supportedResources {
		if resource == supported {
			return []string{resource}, nil
		}
	}
	return nil, fmt.Errorf("unsupported resource %q", resource)
}

func splitResourceArgs(args []string) (resourceArgs, flagArgs []string) {
	flagsWithValues := map[string]bool{
		"-from": true, "--from": true,
		"-to": true, "--to": true,
		"-out": true, "--out": true,
		"-token-file": true, "--token-file": true,
		"-lookback-days": true, "--lookback-days": true,
	}
	takeValue := false
	for _, arg := range args {
		if takeValue {
			flagArgs = append(flagArgs, arg)
			takeValue = false
			continue
		}
		if arg == "--all" || !strings.HasPrefix(arg, "-") {
			resourceArgs = append(resourceArgs, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		name, _, hasValue := strings.Cut(arg, "=")
		takeValue = !hasValue && flagsWithValues[name]
	}
	return resourceArgs, flagArgs
}

func parseResources(args []string) ([]string, error) {
	var resource string
	var all bool
	var positional []string
	for _, arg := range args {
		switch {
		case arg == "--all":
			all = true
		case strings.HasPrefix(arg, "-"):
			return nil, fmt.Errorf("unknown flag %q", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		return nil, errors.New("provide at most one resource")
	}
	if len(positional) == 1 {
		resource = positional[0]
	}
	return selectResources(resource, all)
}

func parseDateRangeArgs(command string, args []string) (fetchOptions, error) {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	opts := fetchOptions{
		to:        time.Now().Format(time.DateOnly),
		tokenFile: defaultTokenFile,
	}

	fs.StringVar(&opts.from, "from", "", "start date (YYYY-MM-DD), required")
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
