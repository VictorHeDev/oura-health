-- +goose Up
CREATE VIEW v_step_reminder_activity AS
SELECT
    day,
    CASE
        WHEN steps >= 0 AND raw->'steps' = to_jsonb(steps) THEN steps
    END AS steps,
    encode(sha256(convert_to(raw::text, 'UTF8')), 'hex') AS snapshot_sha256
FROM daily_activity;

-- +goose Down
DROP VIEW IF EXISTS v_step_reminder_activity;
