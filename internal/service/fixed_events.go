package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"todo/internal/model"
	"unicode/utf8"
)

func validatedFixedEvent(input model.FixedEventInput) (model.FixedEventInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Start = input.Start.UTC().Truncate(time.Microsecond)
	input.End = input.End.UTC().Truncate(time.Microsecond)
	if length := utf8.RuneCountInString(input.Title); length < 1 || length > 120 || strings.ContainsRune(input.Title, 0) {
		return input, fmt.Errorf("%w: title must contain 1–120 characters", model.ErrInvalidFixedEvent)
	}
	if input.Start.IsZero() || input.End.IsZero() || !input.Start.Before(input.End) {
		return input, fmt.Errorf("%w: end must be after start", model.ErrInvalidFixedEvent)
	}
	return input, nil
}

func (s *ScheduleService) CreateEvent(ctx context.Context, userID int, key string, input model.FixedEventInput) (model.FixedEvent, error) {
	if key == "" || len(key) > 128 || strings.TrimSpace(key) == "" {
		return model.FixedEvent{}, fmt.Errorf("%w: Idempotency-Key must contain 1–128 bytes", model.ErrInvalidFixedEvent)
	}
	input, err := validatedFixedEvent(input)
	if err != nil {
		return model.FixedEvent{}, err
	}
	return s.repo.CreateFixedEvent(ctx, userID, key, input)
}

func (s *ScheduleService) UpdateEvent(ctx context.Context, userID int, id int64, patch model.FixedEventPatch) (model.FixedEvent, error) {
	if patch.Title == nil && patch.Start == nil && patch.End == nil {
		return model.FixedEvent{}, model.ErrNothingToUpdate
	}
	event, err := s.repo.GetFixedEvent(ctx, userID, id)
	if err != nil {
		return event, err
	}
	if event.Revision != patch.Revision {
		return model.FixedEvent{}, model.ErrFixedEventConflict
	}
	if patch.Title != nil {
		event.Title = *patch.Title
	}
	if patch.Start != nil {
		event.Start = *patch.Start
	}
	if patch.End != nil {
		event.End = *patch.End
	}
	event.FixedEventInput, err = validatedFixedEvent(event.FixedEventInput)
	if err != nil {
		return model.FixedEvent{}, err
	}
	return s.repo.UpdateFixedEvent(ctx, userID, event)
}

func (s *ScheduleService) DeleteEvent(ctx context.Context, userID int, id, revision int64) error {
	return s.repo.DeleteFixedEvent(ctx, userID, id, revision)
}
