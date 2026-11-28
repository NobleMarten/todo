package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"todo/internal/model"
)

func (pr *PostgresRepo) LoadPlanningSettings(ctx context.Context, userID int) (model.PlanningSettings, bool, error) {
	return loadPlanningSettings(ctx, pr.db, userID)
}

func loadPlanningSettings(ctx context.Context, q queryer, userID int) (model.PlanningSettings, bool, error) {
	var settings model.PlanningSettings
	var raw []byte
	err := q.QueryRowContext(ctx, `
		SELECT revision::text, settings FROM planning_settings WHERE user_id = $1
	`, userID).Scan(&settings.Revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, false, nil
	}
	if err != nil {
		return settings, false, err
	}
	if err := json.Unmarshal(raw, &settings.PlanningPreferences); err != nil {
		return settings, false, err
	}
	return settings, true, nil
}

// SavePlanningSettings checks the expected revision in the same statement that writes the settings.
func (pr *PostgresRepo) SavePlanningSettings(ctx context.Context, userID int, settings model.PlanningSettings) (model.PlanningSettings, error) {
	raw, err := json.Marshal(settings.PlanningPreferences)
	if err != nil {
		return model.PlanningSettings{}, err
	}

	var row *sql.Row
	if settings.Revision == "0" {
		row = pr.db.QueryRowContext(ctx, `
			INSERT INTO planning_settings (user_id, revision, settings)
			VALUES ($1, 1, $2)
			ON CONFLICT (user_id) DO NOTHING
			RETURNING revision::text
		`, userID, raw)
	} else {
		row = pr.db.QueryRowContext(ctx, `
			UPDATE planning_settings SET revision = revision + 1, settings = $2
			WHERE user_id = $1 AND revision::text = $3
			RETURNING revision::text
		`, userID, raw, settings.Revision)
	}
	if err := row.Scan(&settings.Revision); errors.Is(err, sql.ErrNoRows) {
		return model.PlanningSettings{}, model.ErrPlanningSettingsConflict
	} else if err != nil {
		return model.PlanningSettings{}, err
	}
	return settings, nil
}
