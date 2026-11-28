-- +goose Up
CREATE TABLE planning_settings (
    user_id  INT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    revision BIGINT NOT NULL CHECK (revision > 0),
    settings JSONB NOT NULL CHECK (jsonb_typeof(settings) = 'object')
);

-- +goose Down
-- При откате удаляются настройки планирования, существующие задачи и пользователи сохраняются.
DROP TABLE planning_settings;
