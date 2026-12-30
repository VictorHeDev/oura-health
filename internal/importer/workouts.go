package importer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var workoutFields = [...]string{
	"id",
	"day",
	"activity",
	"start_datetime",
	"end_datetime",
	"intensity",
	"source",
	"calories",
	"distance",
}

type workoutRow struct {
	ID  string `json:"id"`
	Day string `json:"day"`
}

func ImportWorkouts(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "workout")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			workout, err := selectedWorkoutFields(raw)
			if err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			var row workoutRow
			if err := json.Unmarshal(workout, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO workouts (id, day, raw)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      raw = EXCLUDED.raw
WHERE workouts.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, []byte(workout))
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}

func selectedWorkoutFields(raw json.RawMessage) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}

	selected := make(map[string]json.RawMessage, len(workoutFields))
	for _, name := range workoutFields {
		if value, ok := fields[name]; ok {
			selected[name] = value
		}
	}
	return json.Marshal(selected)
}
