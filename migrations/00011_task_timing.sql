-- +goose Up
ALTER TABLE tasks
    ADD COLUMN starts_at TIMESTAMPTZ,
    ADD COLUMN duration_minutes INT CHECK (duration_minutes BETWEEN 1 AND 1440),
    ADD COLUMN pinned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN exclude_from_auto_plan BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN revision BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT task_start_requires_day CHECK (starts_at IS NULL OR scheduled_for IS NOT NULL),
    ADD CONSTRAINT task_pin_requires_interval CHECK (NOT pinned OR (starts_at IS NOT NULL AND duration_minutes IS NOT NULL));

-- +goose Down
ALTER TABLE tasks
    DROP CONSTRAINT task_pin_requires_interval,
    DROP CONSTRAINT task_start_requires_day,
    DROP COLUMN revision,
    DROP COLUMN exclude_from_auto_plan,
    DROP COLUMN pinned,
    DROP COLUMN duration_minutes,
    DROP COLUMN starts_at;
