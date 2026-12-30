-- +goose Up
CREATE TABLE workouts (
    id          text PRIMARY KEY,
    day         date NOT NULL,
    raw         jsonb NOT NULL,
    fetched_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX workouts_day_idx ON workouts (day);

-- +goose Down
DROP TABLE IF EXISTS workouts;
