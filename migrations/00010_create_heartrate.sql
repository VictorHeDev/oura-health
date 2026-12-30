-- +goose Up
CREATE TABLE heartrate (
    timestamp   timestamptz NOT NULL,
    source      text NOT NULL,
    raw         jsonb NOT NULL,
    fetched_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (timestamp, source)
);

-- +goose Down
DROP TABLE IF EXISTS heartrate;
