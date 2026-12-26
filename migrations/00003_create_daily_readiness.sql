-- +goose Up
CREATE TABLE daily_readiness (
    id                          text PRIMARY KEY,
    day                         date NOT NULL,
    score                       smallint,
    temperature_deviation       double precision,
    temperature_trend_deviation double precision,
    raw                         jsonb NOT NULL,
    fetched_at                  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX daily_readiness_day_idx ON daily_readiness (day);

-- +goose Down
DROP TABLE IF EXISTS daily_readiness;
