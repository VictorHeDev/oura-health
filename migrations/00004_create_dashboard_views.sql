-- +goose Up
CREATE VIEW v_sleep_score AS
SELECT day, score
FROM daily_sleep
WHERE score IS NOT NULL;

CREATE VIEW v_sleep_score_7d AS
SELECT
    day,
    score,
    avg(score) OVER (ORDER BY day ROWS BETWEEN 6 PRECEDING AND CURRENT ROW) AS score_7d
FROM daily_sleep
WHERE score IS NOT NULL;

CREATE VIEW v_activity AS
SELECT
    day,
    score,
    steps,
    active_calories,
    total_calories,
    target_calories,
    target_meters,
    meters_to_target,
    sedentary_time
FROM daily_activity;

CREATE VIEW v_readiness AS
SELECT
    day,
    score,
    temperature_deviation
FROM daily_readiness;

CREATE VIEW v_resting_hr AS
SELECT
    day,
    (raw #>> '{contributors,resting_heart_rate}')::int AS resting_hr
FROM daily_readiness
WHERE raw #>> '{contributors,resting_heart_rate}' IS NOT NULL;

-- +goose Down
DROP VIEW IF EXISTS v_resting_hr;
DROP VIEW IF EXISTS v_readiness;
DROP VIEW IF EXISTS v_activity;
DROP VIEW IF EXISTS v_sleep_score_7d;
DROP VIEW IF EXISTS v_sleep_score;
