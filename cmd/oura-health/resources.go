package main

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"
)

var supportedResources = [...]string{
	"workout",
	"daily_sleep",
	"daily_spo2",
	"daily_activity",
	"daily_stress",
	"daily_readiness",
	"heartrate",
	"sleep",
	"vO2_max",
}

func selectResources(resources []string, all bool) ([]string, error) {
	if all && len(resources) > 0 {
		return nil, errors.New("cannot combine explicit resources and --all")
	}
	if all {
		return append([]string(nil), supportedResources[:]...), nil
	}
	if len(resources) == 0 {
		return nil, errors.New("provide a resource or --all")
	}
	seen := make(map[string]bool, len(resources))
	for _, resource := range resources {
		if !slices.Contains(supportedResources[:], resource) {
			return nil, fmt.Errorf("unsupported resource %q", resource)
		}
		if seen[resource] {
			return nil, fmt.Errorf("duplicate resource %q", resource)
		}
		seen[resource] = true
	}
	return resources, nil
}

func parseResourceFlags(fs *flag.FlagSet, opts *fetchOptions, args []string, allowMultiple bool) error {
	var resources []string
	var all bool
	var flagArgs []string
	takeValue := false
	for i, arg := range args {
		if arg == "--" {
			resources = append(resources, args[i+1:]...)
			break
		}
		if takeValue {
			flagArgs = append(flagArgs, arg)
			takeValue = false
			continue
		}
		if arg == "--all" {
			all = true
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			resources = append(resources, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		name, _, hasValue := strings.Cut(arg, "=")
		takeValue = !hasValue && expectsValue(fs, name)
	}
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if !allowMultiple && len(resources) > 1 {
		return errors.New("provide at most one resource")
	}
	var err error
	opts.resources, err = selectResources(resources, all)
	return err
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

	if err := parseResourceFlags(fs, &opts, args, false); err != nil {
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

func expectsValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(strings.TrimLeft(name, "-"))
	if f == nil {
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}
