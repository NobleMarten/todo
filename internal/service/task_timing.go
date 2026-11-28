package service

import (
	"context"
	"fmt"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

func (s *TaskService) validateTaskStart(ctx context.Context, userID int, date *model.Date, start *time.Time) error {
	if start == nil {
		return nil
	}
	if date == nil || date.IsZero() {
		return fmt.Errorf("%w: starts_at requires scheduled_for", model.ErrInvalidTaskTiming)
	}
	loc := s.loc
	if s.settings != nil {
		settings, err := s.settings.Get(ctx, userID)
		if err != nil {
			return err
		}
		loc, err = time.LoadLocation(settings.Zone)
		if err != nil {
			return fmt.Errorf("load task planning zone: %w", err)
		}
	}
	local := start.In(loc)
	_, inputOffset := start.Zone()
	_, zoneOffset := local.Zone()
	if model.DateOf(local) != *date || inputOffset != zoneOffset {
		return fmt.Errorf("%w: starts_at must match scheduled_for and the planning zone offset", model.ErrInvalidTaskTiming)
	}
	return nil
}

func validateTaskInterval(timing model.TaskTiming) error {
	if timing.DurationMinutes != nil && (*timing.DurationMinutes < 1 || *timing.DurationMinutes > 1440) {
		return fmt.Errorf("%w: duration_minutes must be between 1 and 1440", model.ErrInvalidTaskTiming)
	}
	if timing.Pinned && (timing.StartsAt == nil || timing.DurationMinutes == nil) {
		return fmt.Errorf("%w: pinning requires a start and an explicit duration", model.ErrInvalidTaskTiming)
	}
	return nil
}

func (s *TaskService) prepareTimingPatch(ctx context.Context, userID int, current model.Task, p *storage.TaskPatch) error {
	if p.ExpectedRevision != nil && *p.ExpectedRevision != current.Revision {
		return model.ErrTaskRevisionConflict
	}
	if !p.EditsTiming() {
		return nil
	}
	if p.ExpectedRevision == nil {
		return fmt.Errorf("%w: revision is required for timing edits", model.ErrInvalidTaskTiming)
	}

	date, timing := current.ScheduledFor, current.TaskTiming
	if p.ScheduledFor.Set {
		date = p.ScheduledFor.Value
		if !p.StartsAt.Set && !sameScheduleDate(current.ScheduledFor, date) {
			timing.StartsAt = nil
		}
	}
	if p.StartsAt.Set {
		if err := s.validateTaskStart(ctx, userID, date, p.StartsAt.Value); err != nil {
			return err
		}
		timing.StartsAt = p.StartsAt.Value
	}
	if p.DurationMinutes.Set {
		timing.DurationMinutes = p.DurationMinutes.Value
	}
	if p.Pinned != nil {
		timing.Pinned = *p.Pinned
	} else if timing.StartsAt == nil || timing.DurationMinutes == nil {
		timing.Pinned = false
	}
	if err := validateTaskInterval(timing); err != nil {
		return err
	}
	// The revision guards the snapshot used to derive both values.
	p.StartsAt = model.Opt[time.Time]{Set: true, Value: timing.StartsAt}
	p.Pinned = &timing.Pinned
	return nil
}

func sameScheduleDate(a, b *model.Date) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
