package importer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type dailySpO2Row struct {
	ID                        string          `json:"id"`
	Day                       string          `json:"day"`
	SpO2Percentage            json.RawMessage `json:"spo2_percentage"`
	BreathingDisturbanceIndex json.RawMessage `json:"breathing_disturbance_index"`
}

func ImportDailySpO2(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "daily_spo2")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row dailySpO2Row
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, j)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, j)
			}

			filtered := map[string]any{
				"id":  row.ID,
				"day": row.Day,
			}
			if len(row.SpO2Percentage) != 0 {
				filtered["spo2_percentage"] = row.SpO2Percentage
			}
			if len(row.BreathingDisturbanceIndex) != 0 {
				filtered["breathing_disturbance_index"] = row.BreathingDisturbanceIndex
			}
			filteredJSON, err := json.Marshal(filtered)
			if err != nil {
				return 0, fmt.Errorf("encode %s item %d: %w", path, j, err)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO daily_spo2 (id, day, raw)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      raw = EXCLUDED.raw
WHERE daily_spo2.raw IS DISTINCT FROM EXCLUDED.raw
`, row.ID, row.Day, filteredJSON)
			if err != nil {
				return 0, fmt.Errorf("upsert %s (%s): %w", row.ID, path, err)
			}
			count++
		}
	}
	return count, nil
}
