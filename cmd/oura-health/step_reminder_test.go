package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixtureActivityFingerprint = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestStepReminderRequiresPositiveGoal(t *testing.T) {
	for _, goal := range []string{"0", "-1"} {
		_, err := parseStepReminderArgs([]string{"--enable", "--goal", goal, "--state-dir", t.TempDir()})
		if err == nil || !strings.Contains(err.Error(), "--goal must be positive") {
			t.Fatalf("goal %s: expected positive goal error, got %v", goal, err)
		}
	}
}

func TestStepReminderEligibility(t *testing.T) {
	t.Setenv("VERIFIED_ACTIVITY_SHA256", fixtureActivityFingerprint)
	for _, tc := range []struct {
		name       string
		now        string
		observed   string
		disabled   bool
		wantLookup bool
	}{
		{"disabled", "2026-07-01T22:00:00Z", "2026-07-01T21:30:00Z", true, false},
		{"missing freshness", "2026-07-01T22:00:00Z", "", false, false},
		{"start inclusive", "2026-07-01T22:00:00Z", "2026-07-01T20:00:00Z", false, true},
		{"too old", "2026-07-01T22:00:00Z", "2026-07-01T19:59:59Z", false, false},
		{"future", "2026-07-01T22:00:00Z", "2026-07-01T22:00:01Z", false, false},
		{"before window", "2026-07-01T21:59:59Z", "2026-07-01T21:00:00Z", false, false},
		{"end exclusive", "2026-07-02T01:00:00Z", "2026-07-01T23:30:00Z", false, false},
		{"UTC date rollover", "2026-07-02T00:10:00Z", "2026-07-01T23:30:00Z", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateDir := filepath.Join(t.TempDir(), "state")
			args := []string{"--goal", "6000", "--timezone", "America/New_York",
				"--window-start", "18:00", "--window-end", "21:00",
				"--state-dir", stateDir, "--activity-verified-at", tc.observed}
			if !tc.disabled {
				args = append(args, "--enable")
			}
			opts, err := parseStepReminderArgs(args)
			if err != nil {
				t.Fatal(err)
			}
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			lookedUp := false
			lookup := func(day string, goal int64, snapshot string) (bool, error) {
				lookedUp = true
				if day != "2026-07-01" || goal != 6000 || snapshot != fixtureActivityFingerprint {
					t.Error("lookup did not get the expected local day, goal, and snapshot")
				}
				return false, nil
			}
			err = remindSteps(opts, func() time.Time { return now }, &output, lookup)
			if err != nil || lookedUp != tc.wantLookup || output.Len() != 0 {
				t.Fatalf("got lookup %t, output %q, error %v", lookedUp, output.String(), err)
			}
			if _, err := os.Stat(stateDir); !os.IsNotExist(err) {
				t.Fatalf("skip should not create state, stat error: %v", err)
			}
		})
	}
}

func TestStepReminderRejectsPriorLocalDay(t *testing.T) {
	now := time.Date(2026, 7, 2, 0, 30, 0, 0, time.UTC)
	opts := stepReminderOptions{
		enabled: true, zone: time.UTC, start: 0, end: 60, verifiedAt: now.Add(-time.Hour),
		snapshot: fixtureActivityFingerprint,
	}
	if day := opts.eligibleDay(now); day != "" {
		t.Fatalf("prior local day should be skipped, got %q", day)
	}
}

func TestStepReminderClaimsOncePerDay(t *testing.T) {
	now := time.Date(2026, 7, 1, 18, 30, 0, 0, time.UTC)
	opts := stepReminderOptions{
		enabled: true, goal: 6000, zone: time.UTC, start: 18 * 60, end: 21 * 60,
		verifiedAt: now.Add(-time.Hour), stateDir: filepath.Join(t.TempDir(), "state"),
		snapshot: fixtureActivityFingerprint,
	}
	type result struct {
		output string
		err    error
	}
	results := make(chan result, 8)
	for range cap(results) {
		go func() {
			var output bytes.Buffer
			err := remindSteps(opts, func() time.Time { return now }, &output, func(string, int64, string) (bool, error) {
				return true, nil
			})
			results <- result{output.String(), err}
		}()
	}
	var output strings.Builder
	for range cap(results) {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		output.WriteString(got.output)
	}
	if got := output.String(); got != stepReminderMessage+"\n" {
		t.Fatalf("expected exactly one generic reminder, got %q", got)
	}
	marker, err := os.ReadFile(filepath.Join(opts.stateDir, "2026-07-01"))
	if err != nil || len(marker) != 0 {
		t.Fatalf("expected an empty marker, got %d bytes, error %v", len(marker), err)
	}
}

func TestStepReminderReleasesUnusedClaim(t *testing.T) {
	for _, tc := range []struct {
		name    string
		expires time.Time
	}{
		{"quiet hours start", time.Date(2026, 7, 1, 21, 0, 0, 0, time.UTC)},
		{"attestation ages out", time.Date(2026, 7, 1, 20, 30, 0, 1, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 7, 1, 18, 30, 0, 0, time.UTC)
			opts := stepReminderOptions{
				enabled: true, goal: 6000, zone: time.UTC, start: 18 * 60, end: 21 * 60,
				verifiedAt: now, stateDir: filepath.Join(t.TempDir(), "state"), snapshot: fixtureActivityFingerprint,
			}
			marker := filepath.Join(opts.stateDir, "2026-07-01")
			clock := func() time.Time {
				if _, err := os.Stat(marker); err == nil {
					return tc.expires
				}
				return now
			}
			var output bytes.Buffer
			err := remindSteps(opts, clock, &output, func(string, int64, string) (bool, error) { return true, nil })
			if err != nil || output.Len() != 0 {
				t.Fatalf("expected expiry before stdout, got output %q, error %v", output.String(), err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("expired run should release its claim, stat error: %v", err)
			}
		})
	}
}

func TestStepReminderRejectsNonPrivateStateDirectory(t *testing.T) {
	for _, mode := range []os.FileMode{0750, 0702} {
		stateDir := t.TempDir()
		if err := os.Chmod(stateDir, mode); err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 7, 1, 18, 30, 0, 0, time.UTC)
		opts := stepReminderOptions{
			enabled: true, goal: 6000, zone: time.UTC, start: 18 * 60, end: 21 * 60,
			verifiedAt: now, stateDir: stateDir, snapshot: fixtureActivityFingerprint,
		}
		var output bytes.Buffer
		err := remindSteps(opts, func() time.Time { return now }, &output, func(string, int64, string) (bool, error) {
			return true, nil
		})
		if err == nil || !strings.Contains(err.Error(), "private") || output.Len() != 0 {
			t.Fatalf("mode %o: expected private state error and no reminder, got %q, %v", mode, output.String(), err)
		}
		entries, err := os.ReadDir(stateDir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("mode %o: expected no markers, got %d entries, error %v", mode, len(entries), err)
		}
	}
}

func TestStepReminderRequiresFingerprint(t *testing.T) {
	t.Setenv("VERIFIED_ACTIVITY_SHA256", "")
	now := time.Date(2026, 7, 1, 18, 30, 0, 0, time.UTC)
	opts := stepReminderOptions{
		enabled: true, zone: time.UTC, start: 18 * 60, end: 21 * 60, verifiedAt: now,
	}
	if day := opts.eligibleDay(now); day != "" {
		t.Fatalf("missing fingerprint should be skipped, got %q", day)
	}
}
