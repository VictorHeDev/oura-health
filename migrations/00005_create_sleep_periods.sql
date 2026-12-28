-- +goose Up
CREATE TABLE sleep_periods (
    id          text PRIMARY KEY,
    day         date NOT NULL,
    raw         jsonb NOT NULL,
    fetched_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sleep_periods_day_idx ON sleep_periods (day);

-- +goose Down
DROP TABLE IF EXISTS sleep_periods;
