-- +goose Up
CREATE TABLE fixed_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    revision BIGINT NOT NULL DEFAULT 1
);
CREATE INDEX fixed_events_user_start_idx ON fixed_events (user_id, starts_at);
CREATE INDEX tasks_user_start_idx ON tasks (user_id, starts_at) WHERE parent_id IS NULL AND starts_at IS NOT NULL;

CREATE TABLE fixed_event_creations (
    user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_key TEXT NOT NULL,
    result JSONB NOT NULL,
    PRIMARY KEY (user_id, request_key)
);

-- +goose Down
DROP TABLE fixed_event_creations;
DROP INDEX tasks_user_start_idx;
DROP TABLE fixed_events;
