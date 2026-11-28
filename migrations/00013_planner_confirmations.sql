-- +goose Up
CREATE TABLE planner_confirmations (
    user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    preview_hash TEXT NOT NULL,
    result JSONB NOT NULL,
    PRIMARY KEY (user_id, request_key),
    UNIQUE (user_id, preview_hash)
);

-- +goose Down
DROP TABLE planner_confirmations;
