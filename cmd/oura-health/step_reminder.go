package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/VictorHeDev/oura-health/internal/db"
)

const (
	stepReminderMessage = "If you feel up to it, consider taking a walk."
	stepActivityMaxAge  = 2 * time.Hour
)

type stepReminderOptions struct {
	enabled    bool
	goal       int64
	zone       *time.Location
	start      int
	end        int
	verifiedAt time.Time
	stateDir   string
}

func runStepReminder(args []string) error {
	opts, err := parseStepReminderArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	return remindSteps(opts, time.Now, os.Stdout, stepsBelowGoal)
}

func parseStepReminderArgs(args []string) (stepReminderOptions, error) {
	fs := flag.NewFlagSet("step-reminder", flag.ContinueOnError)
	var opts stepReminderOptions
	var timezone, start, end, verifiedAt string
	fs.BoolVar(&opts.enabled, "enable", false, "opt in to evaluating the step reminder")
	fs.Int64Var(&opts.goal, "goal", 0, "your daily step goal (positive integer)")
	fs.StringVar(&timezone, "timezone", "", "IANA time zone, such as America/New_York")
	fs.StringVar(&start, "window-start", "", "first allowed local time (HH:MM)")
	fs.StringVar(&end, "window-end", "", "first quiet local time (HH:MM)")
	fs.StringVar(&verifiedAt, "activity-verified-at", "",
		"trusted observation time of today's imported activity (RFC3339)")
	fs.StringVar(&opts.stateDir, "state-dir", "", "private directory for once-per-day markers")

	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() != 0 {
		return opts, errors.New("step-reminder does not accept positional arguments")
	}
	if !opts.enabled {
		return opts, nil
	}
	if opts.goal < 1 || opts.stateDir == "" {
		return opts, errors.New("--goal must be positive and --state-dir is required")
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil || timezone == "" || timezone == "Local" {
		return opts, errors.New("--timezone must be an explicit IANA time zone")
	}
	opts.zone = zone
	startTime, startErr := time.Parse("15:04", start)
	endTime, endErr := time.Parse("15:04", end)
	if startErr != nil || endErr != nil || !endTime.After(startTime) {
		return opts, errors.New("set a same-day --window-start and later --window-end in HH:MM")
	}
	opts.start = startTime.Hour()*60 + startTime.Minute()
	opts.end = endTime.Hour()*60 + endTime.Minute()
	if verifiedAt != "" {
		opts.verifiedAt, err = time.Parse(time.RFC3339, verifiedAt)
		if err != nil {
			return opts, errors.New("--activity-verified-at must be an RFC3339 timestamp")
		}
	}
	return opts, nil
}

func (opts stepReminderOptions) eligibleDay(now time.Time) string {
	if !opts.enabled || opts.verifiedAt.IsZero() {
		return ""
	}
	local := now.In(opts.zone)
	minute := local.Hour()*60 + local.Minute()
	if minute < opts.start || minute >= opts.end {
		return ""
	}
	day := local.Format(time.DateOnly)
	age := now.Sub(opts.verifiedAt)
	if age < 0 || age > stepActivityMaxAge || opts.verifiedAt.In(opts.zone).Format(time.DateOnly) != day {
		return ""
	}
	return day
}

func remindSteps(
	opts stepReminderOptions, now func() time.Time, out io.Writer, belowGoal func(string, int64) (bool, error),
) error {
	day := opts.eligibleDay(now())
	if day == "" {
		return nil
	}
	eligible, err := belowGoal(day, opts.goal)
	if err != nil || !eligible || opts.eligibleDay(now()) != day {
		return err
	}
	if err := os.MkdirAll(opts.stateDir, 0700); err != nil {
		return fmt.Errorf("create step reminder state directory: %w", err)
	}
	// Claim the day before writing; retries stay quiet even if stdout fails.
	marker, err := os.OpenFile(filepath.Join(opts.stateDir, day), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim step reminder day: %w", err)
	}
	if err := marker.Close(); err != nil {
		return fmt.Errorf("close step reminder marker: %w", err)
	}
	if _, err := fmt.Fprintln(out, stepReminderMessage); err != nil {
		return errors.New("write step reminder")
	}
	return nil
}

func stepsBelowGoal(day string, goal int64) (bool, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return false, errors.New("set DATABASE_URL for the step reminder")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := db.Open(ctx, databaseURL)
	if err != nil {
		return false, errors.New("connect to step reminder database")
	}
	defer conn.Close(ctx)

	var below bool
	err = conn.QueryRow(ctx, `
SELECT coalesce(count(*) = 1 AND min(steps) >= 0 AND min(steps) < $2::bigint, false)
FROM v_activity
WHERE day = $1::text::date
`, day, goal).Scan(&below)
	if err != nil {
		return false, errors.New("read daily activity summary for step reminder")
	}
	return below, nil
}
