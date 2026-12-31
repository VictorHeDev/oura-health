package main

import (
	"flag"
	"reflect"
	"strings"
	"testing"
)

var allResources = supportedResources[:]

func TestSelectResources(t *testing.T) {
	tests := []struct {
		name      string
		resources []string
		all       bool
		want      []string
		wantErr   bool
	}{
		{name: "one resource", resources: []string{"sleep"}, want: []string{"sleep"}},
		{name: "daily spo2", resources: []string{"daily_spo2"}, want: []string{"daily_spo2"}},
		{name: "all", all: true, want: allResources},
		{name: "missing", wantErr: true},
		{name: "unknown", resources: []string{"unknown"}, wantErr: true},
		{name: "both", resources: []string{"sleep"}, all: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectResources(tt.resources, tt.all)
			if (err != nil) != tt.wantErr {
				t.Fatalf("selectResources() error = %v, want error %t", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("selectResources() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseResourceArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr string
	}{
		{name: "positional first", args: []string{"sleep", "--from", "2026-11-28"}, want: []string{"sleep"}},
		{name: "positional last", args: []string{"--from", "2026-11-28", "sleep"}, want: []string{"sleep"}},
		{name: "all first", args: []string{"--all", "--lookback-days", "14"}, want: allResources},
		{name: "all last", args: []string{"--lookback-days", "14", "--all"}, want: allResources},
		{name: "missing", args: []string{"--from", "2026-11-28"}, wantErr: "provide a resource or --all"},
		{name: "conflict", args: []string{"sleep", "--all"}, wantErr: "cannot combine explicit resources and --all"},
		{name: "two resources", args: []string{"sleep", "daily_readiness"}, wantErr: "provide at most one resource"},
		{name: "unknown resource", args: []string{"unknown"}, wantErr: `unsupported resource "unknown"`},
		{name: "unknown flag takes precedence", args: []string{"--unknown"}, wantErr: "flag provided but not defined"},
		{
			name: "unknown flag with values", args: []string{"--unknown", "value", "sleep"},
			wantErr: "flag provided but not defined",
		},
		{name: "missing flag value takes precedence", args: []string{"sleep", "--from"}, wantErr: "flag needs an argument"},
		{name: "resource after terminator", args: []string{"--", "sleep"}, want: []string{"sleep"}},
		{
			name: "resource after a flag and terminator",
			args: []string{"--from", "2026-11-28", "--", "sleep"},
			want: []string{"sleep"},
		},
		{
			name:    "two resources around terminator",
			args:    []string{"sleep", "--", "daily_sleep"},
			wantErr: "provide at most one resource",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.String("from", "", "")
			fs.Int("lookback-days", 7, "")
			var opts fetchOptions
			err := parseResourceFlags(fs, &opts, tt.args, false)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseResourceFlags(%v) error = %v, want %q", tt.args, err, tt.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(opts.resources, tt.want) {
				t.Fatalf("parseResourceFlags(%v) = %v, %v; want %v", tt.args, opts.resources, err, tt.want)
			}
		})
	}
}

func TestParseFetchArgs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantRes  []string
		wantFrom string
		wantTo   string
		wantErr  bool
	}{
		{
			name:     "sleep with range",
			args:     []string{"sleep", "--from", "2026-11-28", "--to", "2026-12-21", "--out", "./data"},
			wantRes:  []string{"sleep"},
			wantFrom: "2026-11-28",
			wantTo:   "2026-12-21",
		},
		{
			name:     "all with flags first",
			args:     []string{"--from", "2026-11-28", "--out", "./data", "--all"},
			wantRes:  allResources,
			wantFrom: "2026-11-28",
		},
		{name: "missing resource", args: []string{"--from", "2026-11-28", "--out", "./data"}, wantErr: true},
		{name: "missing from", args: []string{"sleep", "--out", "./data"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseDateRangeArgs("fetch", tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseDateRangeArgs() error = %v, want error %t", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got.resources, tt.wantRes) || got.from != tt.wantFrom {
				t.Fatalf("parseDateRangeArgs() = %+v, want %v from %s", got, tt.wantRes, tt.wantFrom)
			}
			if tt.wantTo != "" && got.to != tt.wantTo {
				t.Fatalf("to = %q, want %q", got.to, tt.wantTo)
			}
		})
	}
}

func TestParseSyncArgs(t *testing.T) {
	args := []string{"sleep", "--lookback-days", "14", "--to", "2026-12-28", "--out", "./data"}
	got, err := parseSyncArgs(args)
	if err != nil {
		t.Fatalf("parseSyncArgs() error = %v", err)
	}
	if !reflect.DeepEqual(got.resources, []string{"sleep"}) || got.from != "2026-12-15" || got.to != "2026-12-28" {
		t.Fatalf("parseSyncArgs() = %+v", got)
	}
	if _, err := parseSyncArgs([]string{"--lookback-days", "14", "--out", "./data"}); err == nil {
		t.Fatal("parseSyncArgs() accepted missing resource")
	}
}

func TestParseSyncExplicitResources(t *testing.T) {
	resources := []string{
		"workout", "daily_sleep", "daily_spo2", "daily_activity", "daily_stress",
		"daily_readiness", "heartrate", "sleep", "vO2_max",
	}
	flags := []string{"--lookback-days", "7", "--to", "2026-03-03", "--out", "./data", "--status-only"}
	got, err := parseSyncArgs(append(flags, resources...))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.resources, resources) || got.from != "2026-02-25" || !got.statusOnly {
		t.Fatalf("parseSyncArgs() = %+v", got)
	}

	for _, selection := range [][]string{{"sleep", "sleep"}, {"sleep", "unknown"}, {"sleep", "--all"}} {
		if _, err := parseSyncArgs(append(flags, selection...)); err == nil {
			t.Errorf("parseSyncArgs() accepted invalid selection %v", selection)
		}
	}
}
