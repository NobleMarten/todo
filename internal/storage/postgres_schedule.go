package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
	"todo/internal/model"

	"github.com/jackc/pgx/v5"
)

type ScheduleInputs struct {
	Settings      model.PlanningSettings
	SettingsFound bool
	Tasks         []model.Task
	Events        []model.FixedEvent
}

// LoadScheduleInputs reads all components from one PostgreSQL snapshot.
// The broad UTC window covers local offsets and tasks up to 1440 minutes long.
// The service applies the exact boundaries in the user's zone.
func (pr *PostgresRepo) LoadScheduleInputs(ctx context.Context, userID int, date model.Date) (ScheduleInputs, error) {
	return pr.loadScheduleSnapshot(ctx, userID, date, false)
}

func (pr *PostgresRepo) LoadPlannerInputs(ctx context.Context, userID int, date model.Date) (ScheduleInputs, error) {
	return pr.loadScheduleSnapshot(ctx, userID, date, true)
}

func (pr *PostgresRepo) loadScheduleSnapshot(ctx context.Context, userID int, date model.Date, planner bool) (ScheduleInputs, error) {
	tx, err := pr.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return ScheduleInputs{}, err
	}
	defer func() { _ = tx.Rollback() }()

	inputs, err := readScheduleInputs(ctx, tx, userID, date, planner)
	if err != nil {
		return ScheduleInputs{}, err
	}
	return inputs, tx.Commit()
}

func readScheduleInputs(ctx context.Context, tx *sql.Tx, userID int, date model.Date, planner bool) (ScheduleInputs, error) {
	settings, found, err := loadPlanningSettings(ctx, tx, userID)
	if err != nil {
		return ScheduleInputs{}, err
	}
	midnight := date.Time(time.UTC)
	from, to := midnight.Add(-48*time.Hour), midnight.Add(48*time.Hour)
	inputs := ScheduleInputs{Settings: settings, SettingsFound: found}
	inputs.Tasks, err = scheduleTasks(ctx, tx, userID, date, from, to, planner)
	if err != nil {
		return ScheduleInputs{}, err
	}
	inputs.Events, err = scheduleEvents(ctx, tx, userID, from, to)
	if err != nil {
		return ScheduleInputs{}, err
	}
	return inputs, nil
}

func scheduleTasks(ctx context.Context, tx *sql.Tx, userID int, date model.Date, from, to time.Time, planner bool) ([]model.Task, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+taskColumns+` FROM tasks t
		WHERE t.user_id = $1 AND t.parent_id IS NULL
		  AND ((t.starts_at >= $2 AND t.starts_at < $3)
		    OR (t.starts_at IS NULL AND NOT t.done AND (t.scheduled_for = $4 OR ($5 AND t.scheduled_for IS NULL)))
		    OR ($5 AND t.done_at >= $2 AND t.done_at < $3))
		ORDER BY t.id`, userID, from, to, date, planner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []model.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

const fixedEventColumns = "id, revision, title, starts_at, ends_at"

func scanFixedEvent(row rowScanner) (model.FixedEvent, error) {
	var event model.FixedEvent
	err := row.Scan(&event.ID, &event.Revision, &event.Title, &event.Start, &event.End)
	event.Start, event.End = event.Start.UTC(), event.End.UTC()
	return event, err
}

func scheduleEvents(ctx context.Context, tx *sql.Tx, userID int, from, to time.Time) ([]model.FixedEvent, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+fixedEventColumns+` FROM fixed_events
		WHERE user_id = $1 AND starts_at < $2 AND ends_at > $3 ORDER BY id`, userID, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []model.FixedEvent
	for rows.Next() {
		event, err := scanFixedEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (pr *PostgresRepo) CreateFixedEvent(ctx context.Context, userID int, key string, input model.FixedEventInput) (model.FixedEvent, error) {
	tx, err := pr.db.BeginTx(ctx, nil)
	if err != nil {
		return model.FixedEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// Serialize creation for one owner so a retry sees the result of the first transaction.
	var owner int
	if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE", userID).Scan(&owner); err != nil {
		return model.FixedEvent{}, err
	}
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT result FROM fixed_event_creations WHERE user_id = $1 AND request_key = $2", owner, key).Scan(&raw)
	if err == nil {
		var event model.FixedEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return model.FixedEvent{}, err
		}
		if event.Title != input.Title || !event.Start.Equal(input.Start) || !event.End.Equal(input.End) {
			return model.FixedEvent{}, model.ErrFixedEventKeyConflict
		}
		return event, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return model.FixedEvent{}, err
	}
	event, err := scanFixedEvent(tx.QueryRowContext(ctx, `
		INSERT INTO fixed_events (user_id, title, starts_at, ends_at)
		VALUES ($1, $2, $3, $4) RETURNING `+fixedEventColumns, owner, input.Title, input.Start, input.End))
	if err != nil {
		return model.FixedEvent{}, err
	}
	raw, err = json.Marshal(event)
	if err != nil {
		return model.FixedEvent{}, err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO fixed_event_creations (user_id, request_key, result) VALUES ($1, $2, $3)", owner, key, raw); err != nil {
		return model.FixedEvent{}, err
	}
	return event, tx.Commit()
}

func (pr *PostgresRepo) GetFixedEvent(ctx context.Context, userID int, id int64) (model.FixedEvent, error) {
	event, err := scanFixedEvent(pr.db.QueryRowContext(ctx,
		"SELECT "+fixedEventColumns+" FROM fixed_events WHERE user_id = $1 AND id = $2", userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return model.FixedEvent{}, model.ErrFixedEventNotFound
	}
	return event, err
}

func (pr *PostgresRepo) UpdateFixedEvent(ctx context.Context, userID int, event model.FixedEvent) (model.FixedEvent, error) {
	saved, err := scanFixedEvent(pr.db.QueryRowContext(ctx, `
		UPDATE fixed_events SET title = @title, starts_at = @start, ends_at = @end, revision = revision + 1
		WHERE user_id = @owner AND id = @id AND revision = @revision RETURNING `+fixedEventColumns,
		pgx.NamedArgs{"owner": userID, "id": event.ID, "revision": event.Revision,
			"title": event.Title, "start": event.Start, "end": event.End}))
	if errors.Is(err, sql.ErrNoRows) {
		return model.FixedEvent{}, pr.fixedEventWriteMiss(ctx, userID, event.ID)
	}
	return saved, err
}

func (pr *PostgresRepo) DeleteFixedEvent(ctx context.Context, userID int, id, revision int64) error {
	var deleted int64
	err := pr.db.QueryRowContext(ctx, `
		DELETE FROM fixed_events WHERE user_id = $1 AND id = $2 AND revision = $3 RETURNING id
	`, userID, id, revision).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return pr.fixedEventWriteMiss(ctx, userID, id)
	}
	return err
}

func (pr *PostgresRepo) fixedEventWriteMiss(ctx context.Context, userID int, id int64) error {
	if _, err := pr.GetFixedEvent(ctx, userID, id); err != nil {
		return err
	}
	return model.ErrFixedEventConflict
}
