package importer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func ImportVO2Max(ctx context.Context, conn *pgx.Conn, runDir string) (int, error) {
	names, pages, err := readPages(runDir, "vO2_max")
	if err != nil {
		return 0, err
	}

	count := 0
	for i, p := range pages {
		path := names[i]
		for j, raw := range p.Data {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			id, err := requiredString(fields, "id")
			if err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			day, err := requiredString(fields, "day")
			if err != nil {
				return 0, fmt.Errorf("decode %s item %d: %w", path, j, err)
			}
			allowed := make(map[string]json.RawMessage, 4)
			for _, key := range []string{"id", "day", "timestamp", "vo2_max"} {
				if value, ok := fields[key]; ok {
					allowed[key] = value
				}
			}
			document, err := json.Marshal(allowed)
			if err != nil {
				return 0, fmt.Errorf("encode %s item %d: %w", path, j, err)
			}

			_, err = conn.Exec(ctx, `
INSERT INTO vo2_max (id, day, raw)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
  SET day = EXCLUDED.day,
      raw = EXCLUDED.raw
WHERE vo2_max.raw IS DISTINCT FROM EXCLUDED.raw
`, id, day, document)
			if err != nil {
				return 0, fmt.Errorf("upsert %s item %d: %w", path, j, err)
			}
			count++
		}
	}
	return count, nil
}

func requiredString(fields map[string]json.RawMessage, key string) (string, error) {
	var value string
	if err := json.Unmarshal(fields[key], &value); err != nil || value == "" {
		return "", fmt.Errorf("missing %s", key)
	}
	return value, nil
}
