package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"text/tabwriter"
	"time"

	"github.com/VictorHeDev/oura-health/internal/auth"
	"github.com/VictorHeDev/oura-health/internal/client"
	"github.com/VictorHeDev/oura-health/internal/config"
	"github.com/VictorHeDev/oura-health/internal/models"
)

const (
	defaultTokenFile = ".oura-tokens.json"
	days             = 7
)

func main() {
	if len(os.Args) > 1 {
		if err := runCommand(os.Args[1], os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	config.LoadEnv()

	tokens, err := auth.Load(defaultTokenFile)
	if err != nil {
		log.Fatalf("load tokens: %v", err)
	}

	if tokens.Expired() {
		fmt.Println("Access token expired, refreshing...")
		if err := tokens.Refresh(context.Background(), config.GetClientID(), config.GetClientSecret()); err != nil {
			log.Fatalf("refresh token: %v", err)
		}
		if err := tokens.Save(defaultTokenFile); err != nil {
			log.Fatalf("save tokens: %v", err)
		}
	}

	oura := client.NewOuraClient(tokens.AccessToken)

	end := time.Now()
	start := end.AddDate(0, 0, -(days - 1))
	startDate, endDate := start.Format(time.DateOnly), end.Format(time.DateOnly)
	ctx := context.Background()

	sleep, err := oura.DailySleep(ctx, startDate, endDate)
	if err != nil {
		log.Fatalf("fetch daily sleep: %v", err)
	}

	activity, err := oura.DailyActivity(ctx, startDate, endDate)
	if err != nil {
		log.Fatalf("fetch daily activity: %v", err)
	}

	readiness, err := oura.DailyReadiness(ctx, startDate, endDate)
	if err != nil {
		log.Fatalf("fetch daily readiness: %v", err)
	}

	printStats(startDate, endDate, sleep, activity, readiness)
}

func runCommand(command string, args []string) error {
	switch command {
	case "fetch":
		return runFetch(args)
	case "import":
		return runImport(args)
	case "backfill":
		return runBackfill(args)
	case "sync":
		return runSync(args)
	case "step-reminder":
		return runStepReminder(args)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func printStats(
	startDate, endDate string,
	sleep []models.DailySleep,
	activity []models.DailyActivity,
	readiness []models.DailyReadiness,
) {
	sleepScore := make(map[string]*int, len(sleep))
	for _, s := range sleep {
		sleepScore[s.Day] = s.Score
	}

	readinessScore := make(map[string]*int, len(readiness))
	for _, r := range readiness {
		readinessScore[r.Day] = r.Score
	}

	activityByDay := make(map[string]models.DailyActivity, len(activity))
	for _, a := range activity {
		activityByDay[a.Day] = a
	}

	fmt.Printf("Oura stats %s .. %s\n\n", startDate, endDate)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "DATE\tSLEEP\tREADINESS\tSTEPS\tACTIVE CAL\tTOTAL CAL\tTARGET CAL")

	var sleepSum, sleepCount, readinessSum, readinessCount int
	var stepsSum, activeSum, totalSum, targetSum, activityDays int

	day, err := time.Parse(time.DateOnly, startDate)
	if err != nil {
		log.Fatalf("parse start date: %v", err)
	}

	for range days {
		key := day.Format(time.DateOnly)
		a := activityByDay[key]

		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%d\n",
			key,
			formatScore(sleepScore[key]),
			formatScore(readinessScore[key]),
			a.Steps,
			a.ActiveCalories,
			a.TotalCalories,
			a.TargetCalories,
		)

		if s := sleepScore[key]; s != nil {
			sleepSum += *s
			sleepCount++
		}
		if r := readinessScore[key]; r != nil {
			readinessSum += *r
			readinessCount++
		}
		if a.ID != "" {
			stepsSum += a.Steps
			activeSum += a.ActiveCalories
			totalSum += a.TotalCalories
			targetSum += a.TargetCalories
			activityDays++
		}

		day = day.AddDate(0, 0, 1)
	}

	fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
		"average",
		formatAverage(sleepSum, sleepCount),
		formatAverage(readinessSum, readinessCount),
		formatWholeAverage(stepsSum, activityDays),
		formatWholeAverage(activeSum, activityDays),
		formatWholeAverage(totalSum, activityDays),
		formatWholeAverage(targetSum, activityDays),
	)

	if err := w.Flush(); err != nil {
		log.Fatalf("print stats: %v", err)
	}
}

// formatScore shows "-" for days Oura has not scored yet, which is why the
// models use *int instead of int: a missing score and a score of 0 are different.
func formatScore(score *int) string {
	if score == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *score)
}

func formatAverage(sum, count int) string {
	if count == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f", float64(sum)/float64(count))
}

func formatWholeAverage(sum, count int) string {
	if count == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f", float64(sum)/float64(count))
}
