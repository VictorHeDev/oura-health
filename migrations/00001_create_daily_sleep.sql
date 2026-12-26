-- +goose Up
CREATE TABLE daily_sleep (
    id          text PRIMARY KEY,
    day         date NOT NULL,
    score       smallint,
    raw         jsonb NOT NULL,
    fetched_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX daily_sleep_day_idx ON daily_sleep (day);

-- +goose Down
DROP TABLE IF EXISTS daily_sleep;
