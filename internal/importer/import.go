package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/jackc/pgx/v5"
)

type page struct {
	Data []json.RawMessage `json:"data"`
}

func ImportRun(ctx context.Context, conn *pgx.Conn, runDir string) (map[string]int, error) {
	counts := make(map[string]int)

	importers := []struct {
		name string
		fn   func(context.Context, *pgx.Conn, string) (int, error)
	}{
		{name: "workout", fn: ImportWorkouts},
		{name: "daily_sleep", fn: ImportDailySleep},
		{name: "daily_spo2", fn: ImportDailySpO2},
		{name: "daily_activity", fn: ImportDailyActivity},
		{name: "daily_stress", fn: ImportDailyStress},
		{name: "daily_readiness", fn: ImportDailyReadiness},
		{name: "heartrate", fn: ImportHeartRate},
		{name: "sleep", fn: ImportSleepPeriods},
		{name: "vO2_max", fn: ImportVO2Max},
	}

	for _, imp := range importers {
		dir := filepath.Join(runDir, imp.name)
		if _, err := os.Stat(dir); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("stat %s: %w", dir, err)
		}
		n, err := imp.fn(ctx, conn, runDir)
		if err != nil {
			return nil, err
		}
		counts[imp.name] = n
	}

	return counts, nil
}

func readPages(runDir, resource string) ([]string, []page, error) {
	dir := filepath.Join(runDir, resource)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", dir, err)
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var names []string
	var pages []page
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", path, err)
		}
		var p page
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, nil, fmt.Errorf("decode %s: %w", path, err)
		}
		names = append(names, path)
		pages = append(pages, p)
	}
	return names, pages, nil
}

type dailySleepRow struct {
	ID    string `json:"id"`
	Day   string `json:"day"`
	Score *int   `json:"score"`
}

type sleepPeriodRow struct {
	ID  string `json:"id"`
	Day string `json:"day"`
}

func ImportDailySleep(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "daily_sleep")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row dailySleepRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			_, err := conn.Exec(ctx, `
INSERT INTO daily_sleep (id, day, score, raw)
VALUES ($1, $2, $3, $4)
ON CONFLICT (id) DO UPDATE
  SET day   = EXCLUDED.day,
      score = EXCLUDED.score,
      raw   = EXCLUDED.raw
WHERE daily_sleep.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, row.Score, []byte(raw))
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}

func ImportSleepPeriods(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "sleep")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row sleepPeriodRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}
			storedRaw, err := stripSleepPeriodFields(raw)
			if err != nil {
				return 0, fmt.Errorf("sanitize %s item %d: %w", path, j, err)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO sleep_periods (id, day, raw)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      raw = EXCLUDED.raw
WHERE sleep_periods.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, storedRaw)
			if err != nil {
				return 0, fmt.Errorf("upsert %s item %d: %w", path, j, err)
			}
			count++
		}
	}
	return count, nil
}

func stripSleepPeriodFields(raw json.RawMessage) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	delete(fields, "ring_id")
	delete(fields, "low_battery_alert")
	return json.Marshal(fields)
}

type dailyActivityRow struct {
	ID                 string `json:"id"`
	Day                string `json:"day"`
	Score              *int   `json:"score"`
	Steps              int    `json:"steps"`
	ActiveCalories     int    `json:"active_calories"`
	TotalCalories      int    `json:"total_calories"`
	TargetCalories     int    `json:"target_calories"`
	TargetMeters       int    `json:"target_meters"`
	MetersToTarget     int    `json:"meters_to_target"`
	SedentaryTime      int    `json:"sedentary_time"`
	LowActivityTime    int    `json:"low_activity_time"`
	MediumActivityTime int    `json:"medium_activity_time"`
	HighActivityTime   int    `json:"high_activity_time"`
}

func ImportDailyActivity(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "daily_activity")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row dailyActivityRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			_, err := conn.Exec(ctx, `
INSERT INTO daily_activity (
	id, day, score, steps, active_calories, total_calories, target_calories,
	target_meters, meters_to_target, sedentary_time, low_activity_time,
	medium_activity_time, high_activity_time, raw
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      score = EXCLUDED.score,
      steps = EXCLUDED.steps,
      active_calories = EXCLUDED.active_calories,
      total_calories = EXCLUDED.total_calories,
      target_calories = EXCLUDED.target_calories,
      target_meters = EXCLUDED.target_meters,
      meters_to_target = EXCLUDED.meters_to_target,
      sedentary_time = EXCLUDED.sedentary_time,
      low_activity_time = EXCLUDED.low_activity_time,
      medium_activity_time = EXCLUDED.medium_activity_time,
      high_activity_time = EXCLUDED.high_activity_time,
      raw = EXCLUDED.raw
WHERE daily_activity.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, row.Score, row.Steps, row.ActiveCalories, row.TotalCalories,
				row.TargetCalories, row.TargetMeters, row.MetersToTarget, row.SedentaryTime,
				row.LowActivityTime, row.MediumActivityTime, row.HighActivityTime, []byte(raw))
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}

type dailyReadinessRow struct {
	ID                        string   `json:"id"`
	Day                       string   `json:"day"`
	Score                     *int     `json:"score"`
	TemperatureDeviation      *float64 `json:"temperature_deviation"`
	TemperatureTrendDeviation *float64 `json:"temperature_trend_deviation"`
}

func ImportDailyReadiness(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "daily_readiness")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row dailyReadinessRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			_, err := conn.Exec(ctx, `
INSERT INTO daily_readiness (id, day, score, temperature_deviation, temperature_trend_deviation, raw)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      score = EXCLUDED.score,
      temperature_deviation = EXCLUDED.temperature_deviation,
      temperature_trend_deviation = EXCLUDED.temperature_trend_deviation,
      raw = EXCLUDED.raw
WHERE daily_readiness.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, row.Score, row.TemperatureDeviation, row.TemperatureTrendDeviation, []byte(raw))
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}
