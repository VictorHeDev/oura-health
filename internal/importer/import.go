package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/VictorHeDev/oura-health/internal/models"
	"github.com/jackc/pgx/v5"
)

type dailySleepRow struct {
	ID    string          `json:"id"`
	Day   string          `json:"day"`
	Score *int            `json:"score"`
	Raw   json.RawMessage `json:"-"`
}

func ImportDailySleep(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	dir := filepath.Join(runDir, "daily_sleep")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", dir, err)
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	count := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", path, err)
		}

		var page models.Response[json.RawMessage]
		if err := json.Unmarshal(body, &page); err != nil {
			return 0, fmt.Errorf("decode %s: %w", path, err)
		}

		for i, raw := range page.Data {
			var row dailySleepRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, i, err)
			}
			if row.ID == "" {
				return 0, fmt.Errorf("decode %s item %d: missing id", path, i)
			}
			if row.Day == "" {
				return 0, fmt.Errorf("decode %s item %d: missing day", path, i)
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
