-- +goose Up
CREATE TABLE daily_stress (
    id            text PRIMARY KEY,
    day           date NOT NULL,
    raw           jsonb NOT NULL,
    fetched_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX daily_stress_day_idx ON daily_stress (day);

-- +goose Down
DROP TABLE IF EXISTS daily_stress;
