-- +goose Up
CREATE TABLE daily_activity (
    id                    text PRIMARY KEY,
    day                   date NOT NULL,
    score                 smallint,
    steps                 integer,
    active_calories       integer,
    total_calories        integer,
    target_calories       integer,
    target_meters         integer,
    meters_to_target      integer,
    sedentary_time        integer,
    low_activity_time     integer,
    medium_activity_time  integer,
    high_activity_time    integer,
    raw                   jsonb NOT NULL,
    fetched_at            timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX daily_activity_day_idx ON daily_activity (day);

-- +goose Down
DROP TABLE IF EXISTS daily_activity;
