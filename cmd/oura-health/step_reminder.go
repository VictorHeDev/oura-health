package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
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
	snapshot   string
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
	opts.snapshot = strings.ToLower(os.Getenv("VERIFIED_ACTIVITY_SHA256"))
	if opts.snapshot != "" {
		sum, err := hex.DecodeString(opts.snapshot)
		if err != nil || len(sum) != 32 {
			return opts, errors.New("VERIFIED_ACTIVITY_SHA256 must be a hex SHA-256 fingerprint")
		}
	}
	return opts, nil
}

func (opts stepReminderOptions) eligibleDay(now time.Time) string {
	if !opts.enabled || opts.verifiedAt.IsZero() || opts.snapshot == "" {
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
	opts stepReminderOptions, now func() time.Time, out io.Writer, belowGoal func(string, int64, string) (bool, error),
) error {
	day := opts.eligibleDay(now())
	if day == "" {
		return nil
	}
	eligible, err := belowGoal(day, opts.goal, opts.snapshot)
	if err != nil || !eligible || opts.eligibleDay(now()) != day {
		return err
	}
	if err := os.MkdirAll(opts.stateDir, 0700); err != nil {
		return fmt.Errorf("create step reminder state directory: %w", err)
	}
	state, err := os.OpenRoot(opts.stateDir)
	if err != nil {
		return fmt.Errorf("open step reminder state directory: %w", err)
	}
	defer state.Close()
	info, err := state.Stat(".")
	if err != nil {
		return fmt.Errorf("inspect step reminder state directory: %w", err)
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(owner.Uid) != os.Geteuid() || info.Mode().Perm()&0077 != 0 {
		return errors.New("step reminder state directory must be owned by the current user and private")
	}
	// Claim the day before writing; retries stay quiet even if stdout fails.
	marker, err := state.OpenFile(day, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim step reminder day: %w", err)
	}
	if err := marker.Close(); err != nil {
		return fmt.Errorf("close step reminder marker: %w", err)
	}
	if opts.eligibleDay(now()) != day {
		if err := state.Remove(day); err != nil {
			return fmt.Errorf("release unused step reminder marker: %w", err)
		}
		return nil
	}
	if _, err := fmt.Fprintln(out, stepReminderMessage); err != nil {
		return errors.New("write step reminder")
	}
	return nil
}

func stepsBelowGoal(day string, goal int64, snapshot string) (bool, error) {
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
SELECT count(*) = 1 AND coalesce(bool_and(
    activity.steps >= 0 AND activity.steps < $2::bigint
    AND source.raw->'steps' = to_jsonb(activity.steps)
    AND encode(sha256(convert_to(source.raw::text, 'UTF8')), 'hex') = $3
), false)
FROM v_activity AS activity
JOIN daily_activity AS source USING (day)
WHERE activity.day = $1::text::date
`, day, goal, snapshot).Scan(&below)
	if err != nil {
		return false, errors.New("read daily activity summary for step reminder")
	}
	return below, nil
}
