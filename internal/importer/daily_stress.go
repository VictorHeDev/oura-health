package importer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type dailyStressRow struct {
	ID  string `json:"id"`
	Day string `json:"day"`
}

func ImportDailyStress(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "daily_stress")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row dailyStressRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			fields := make(map[string]json.RawMessage)
			if err := json.Unmarshal(raw, &fields); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			filtered := make(map[string]json.RawMessage, 5)
			for _, key := range []string{"id", "day", "day_summary", "recovery_high", "stress_high"} {
				if value, ok := fields[key]; ok {
					filtered[key] = value
				}
			}
			filteredRaw, err := json.Marshal(filtered)
			if err != nil {
				return 0, fmt.Errorf("encode %s item %d: %w", path, j, err)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO daily_stress (id, day, raw)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      raw = EXCLUDED.raw
WHERE (daily_stress.day, daily_stress.raw) IS DISTINCT FROM (EXCLUDED.day, EXCLUDED.raw)
`, row.ID, row.Day, filteredRaw)
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}
