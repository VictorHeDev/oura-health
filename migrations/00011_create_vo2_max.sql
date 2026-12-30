-- +goose Up
CREATE TABLE vo2_max (
    id          text PRIMARY KEY,
    day         date NOT NULL,
    raw         jsonb NOT NULL,
    fetched_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX vo2_max_day_idx ON vo2_max (day);

-- +goose Down
DROP TABLE IF EXISTS vo2_max;
