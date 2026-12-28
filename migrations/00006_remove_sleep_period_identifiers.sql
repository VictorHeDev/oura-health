-- +goose Up
UPDATE sleep_periods
SET raw = raw - 'ring_id' - 'low_battery_alert'
WHERE raw ? 'ring_id' OR raw ? 'low_battery_alert';

-- +goose Down
-- Removed values cannot be recovered.
