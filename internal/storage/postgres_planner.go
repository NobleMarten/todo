package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"todo/internal/model"
)

type PlanCommit struct {
	Date                          model.Date
	Key, RequestHash, PreviewHash string
}

// LookupPlanConfirmation also permits replay after preview expiry or a process restart.
func (pr *PostgresRepo) LookupPlanConfirmation(ctx context.Context, userID int, key, hash string) (model.Schedule, bool, error) {
	return lookupPlanConfirmation(ctx, pr.db, userID, key, hash)
}

func lookupPlanConfirmation(ctx context.Context, q queryer, userID int, key, hash string) (model.Schedule, bool, error) {
	var seen string
	var raw []byte
	err := q.QueryRowContext(ctx, `
		SELECT request_hash, result FROM planner_confirmations WHERE user_id = $1 AND request_key = $2
	`, userID, key).Scan(&seen, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Schedule{}, false, nil
	}
	if err != nil {
		return model.Schedule{}, false, err
	}
	if seen != hash {
		return model.Schedule{}, false, fmt.Errorf("%w: idempotency key already used", model.ErrPlanConflict)
	}
	var schedule model.Schedule
	err = json.Unmarshal(raw, &schedule)
	return schedule, true, err
}

// ConfirmPlan holds write locks only while validating a confirmation and applying it.
// This makes legacy task/event/settings writes participate without separate write protocols.
func (pr *PostgresRepo) ConfirmPlan(
	ctx context.Context, userID int, commit PlanCommit,
	validate func(ScheduleInputs) ([]model.PlanPlacement, error),
	summarize func(ScheduleInputs) (model.Schedule, error),
) (model.Schedule, error) {
	tx, err := pr.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Schedule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '2s'"); err != nil {
		return model.Schedule{}, err
	}
	if _, err := tx.ExecContext(ctx, "LOCK TABLE tasks, fixed_events, planning_settings IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return model.Schedule{}, err
	}
	if cached, found, err := lookupPlanConfirmation(ctx, tx, userID, commit.Key, commit.RequestHash); err != nil || found {
		return cached, err
	}

	var used bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM planner_confirmations WHERE user_id = $1 AND preview_hash = $2)",
		userID, commit.PreviewHash).Scan(&used); err != nil {
		return model.Schedule{}, err
	}
	if used {
		return model.Schedule{}, fmt.Errorf("%w: preview already confirmed", model.ErrPlanConflict)
	}

	inputs, err := readScheduleInputs(ctx, tx, userID, commit.Date, true)
	if err != nil {
		return model.Schedule{}, err
	}
	placements, err := validate(inputs)
	if err != nil {
		return model.Schedule{}, err
	}
	for _, placement := range placements {
		row := tx.QueryRowContext(ctx, `
			UPDATE tasks SET scheduled_for = $3, starts_at = $4, pinned = $5,
				duration_minutes = COALESCE($6, duration_minutes),
				revision = revision + 1, updated_at = now()
			WHERE user_id = $1 AND id = $2 AND NOT done AND parent_id IS NULL
			  AND (scheduled_for IS NULL OR scheduled_for = $3)
			RETURNING id
		`, userID, placement.TaskID, commit.Date, placement.Start, placement.Pinned, placement.DurationMinutes)
		var id int
		if err := row.Scan(&id); errors.Is(err, sql.ErrNoRows) {
			return model.Schedule{}, model.ErrPlanConflict
		} else if err != nil {
			return model.Schedule{}, err
		}
	}
	inputs, err = readScheduleInputs(ctx, tx, userID, commit.Date, false)
	if err != nil {
		return model.Schedule{}, err
	}
	schedule, err := summarize(inputs)
	if err != nil {
		return model.Schedule{}, err
	}
	raw, err := json.Marshal(schedule)
	if err != nil {
		return model.Schedule{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO planner_confirmations (user_id, request_key, request_hash, preview_hash, result)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, commit.Key, commit.RequestHash, commit.PreviewHash, raw); err != nil {
		return model.Schedule{}, err
	}
	return schedule, tx.Commit()
}
