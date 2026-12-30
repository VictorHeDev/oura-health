package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type heartRateRow struct {
	Timestamp string `json:"timestamp"`
	Source    string `json:"source"`
	BPM       int    `json:"bpm"`
}

func ImportHeartRate(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "heartrate")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var row heartRateRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			timestamp, err := time.Parse(time.RFC3339, row.Timestamp)
			if err != nil {
				return 0, fmt.Errorf("decode %s item %d: invalid timestamp", path, j)
			}
			if row.Source == "" {
				return 0, fmt.Errorf("decode %s item %d: missing source", path, j)
			}
			if row.BPM <= 0 {
				return 0, fmt.Errorf("decode %s item %d: invalid bpm", path, j)
			}

			approved, err := json.Marshal(row)
			if err != nil {
				return 0, fmt.Errorf("encode %s item %d: %w", path, j, err)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO heartrate (timestamp, source, raw)
VALUES ($1, $2, $3)
ON CONFLICT (timestamp, source) DO UPDATE
  SET raw = EXCLUDED.raw
WHERE heartrate.raw IS DISTINCT FROM EXCLUDED.raw
`, timestamp, row.Source, approved)
			if err != nil {
				return 0, fmt.Errorf("upsert %s item %d: %w", path, j, err)
			}
			count++
		}
	}
	return count, nil
}
