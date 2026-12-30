-- +goose Up
CREATE TABLE daily_spo2 (
    id         text PRIMARY KEY,
    day        date NOT NULL,
    raw        jsonb NOT NULL,
    fetched_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX daily_spo2_day_idx ON daily_spo2 (day);

-- +goose Down
DROP TABLE IF EXISTS daily_spo2;
