package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

type ScheduleRepo interface {
	LoadScheduleInputs(context.Context, int, model.Date) (storage.ScheduleInputs, error)
	CreateFixedEvent(context.Context, int, string, model.FixedEventInput) (model.FixedEvent, error)
	GetFixedEvent(context.Context, int, int64) (model.FixedEvent, error)
	UpdateFixedEvent(context.Context, int, model.FixedEvent) (model.FixedEvent, error)
	DeleteFixedEvent(context.Context, int, int64, int64) error
}

type ScheduleService struct {
	repo        ScheduleRepo
	defaultZone string
}

func NewScheduleService(repo ScheduleRepo, loc *time.Location) *ScheduleService {
	return &ScheduleService{repo: repo, defaultZone: loc.String()}
}

func (s *ScheduleService) Get(ctx context.Context, userID int, date model.Date) (model.Schedule, error) {
	in, err := s.repo.LoadScheduleInputs(ctx, userID, date)
	if err != nil {
		return model.Schedule{}, err
	}
	if !in.SettingsFound {
		in.Settings = defaultPlanningSettings(s.defaultZone)
	}
	return buildSchedule(date, in)
}

type scheduleInterval struct {
	start, end time.Time
}

func (i scheduleInterval) length() time.Duration { return i.end.Sub(i.start) }

func intersect(a, b scheduleInterval) (scheduleInterval, bool) {
	if b.start.After(a.start) {
		a.start = b.start
	}
	if b.end.Before(a.end) {
		a.end = b.end
	}
	return a, a.start.Before(a.end)
}

// startOfLocalDay also handles skipped midnight and calendar days with 23 or 25 hours.
func startOfLocalDay(date model.Date, loc *time.Location) time.Time {
	const width = 48 * 60 * 60
	from := date.Time(time.UTC).Add(-24 * time.Hour)
	second := sort.Search(width, func(second int) bool {
		local := from.Add(time.Duration(second) * time.Second).In(loc)
		return !model.DateOf(local).Before(date)
	})
	return from.Add(time.Duration(second) * time.Second)
}

// Match wall-clock windows against real minutes. A gap contributes zero minutes
// and both occurrences of a repeated local minute contribute separately.
func availableIntervals(day scheduleInterval, loc *time.Location, windows []model.AvailabilityWindow) []scheduleInterval {
	weekday := (int(day.start.In(loc).Weekday())+6)%7 + 1
	var today []model.AvailabilityWindow
	for _, window := range windows {
		if window.Weekday == weekday {
			today = append(today, window)
		}
	}
	if len(today) == 0 {
		return nil
	}
	var intervals []scheduleInterval
	for t := day.start; t.Before(day.end); t = t.Add(time.Minute) {
		clock := t.In(loc).Format("15:04")
		open := slices.ContainsFunc(today, func(w model.AvailabilityWindow) bool {
			return w.Start <= clock && clock < w.End
		})
		if !open {
			continue
		}
		end := t.Add(time.Minute)
		if end.After(day.end) {
			end = day.end
		}
		if n := len(intervals); n != 0 && intervals[n-1].end.Equal(t) {
			intervals[n-1].end = end
		} else {
			intervals = append(intervals, scheduleInterval{t, end})
		}
	}
	return intervals
}

// subtract removes the union of busy intervals from each availability window.
func subtract(available, busy []scheduleInterval) []scheduleInterval {
	busy = slices.Clone(busy)
	slices.SortFunc(busy, func(a, b scheduleInterval) int { return a.start.Compare(b.start) })
	var free []scheduleInterval
	for _, window := range available {
		cursor := window.start
		for _, occupied := range busy {
			occupied, intersects := intersect(window, occupied)
			if !intersects || !occupied.end.After(cursor) {
				continue
			}
			if cursor.Before(occupied.start) {
				free = append(free, scheduleInterval{cursor, occupied.start})
			}
			cursor = occupied.end
		}
		if cursor.Before(window.end) {
			free = append(free, scheduleInterval{cursor, window.end})
		}
	}
	return free
}

func containsOverlap(busy []scheduleInterval) bool {
	ordered := slices.Clone(busy)
	slices.SortFunc(ordered, func(a, b scheduleInterval) int { return a.start.Compare(b.start) })
	var end time.Time
	for _, item := range ordered {
		if item.start.Before(end) {
			return true
		}
		end = item.end
	}
	return false
}

func buildSchedule(date model.Date, in storage.ScheduleInputs) (model.Schedule, error) {
	settings := in.Settings
	loc, err := time.LoadLocation(settings.Zone)
	if err != nil {
		return model.Schedule{}, fmt.Errorf("load schedule zone: %w", err)
	}
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode(struct {
		Date   model.Date
		Inputs storage.ScheduleInputs
	}{date, in}); err != nil {
		return model.Schedule{}, err
	}
	schedule := model.Schedule{
		Date: date, Zone: settings.Zone, Revision: hex.EncodeToString(hash.Sum(nil)),
		Blocks: []model.ScheduleBlock{}, UntimedTaskIDs: []int{}, Warnings: []string{},
	}
	day := scheduleInterval{startOfLocalDay(date, loc), startOfLocalDay(date.AddDays(1), loc)}
	var busy, fixed []scheduleInterval
	for _, event := range in.Events {
		portion, ok := intersect(day, scheduleInterval{event.Start, event.End})
		if !ok {
			continue
		}
		fixed = append(fixed, portion)
		schedule.Blocks = append(schedule.Blocks, model.ScheduleBlock{
			Kind: "event", ID: strconv.FormatInt(event.ID, 10), Revision: strconv.FormatInt(event.Revision, 10),
			Title: event.Title, Start: event.Start, End: event.End,
		})
	}
	busy = append(busy, fixed...)
	var taskTime time.Duration
	for _, task := range in.Tasks {
		if task.StartsAt == nil {
			if !task.Done && task.ScheduledFor != nil && *task.ScheduledFor == date {
				schedule.UntimedTaskIDs = append(schedule.UntimedTaskIDs, task.ID)
			}
			continue
		}
		minutes := settings.DefaultMinutes
		if task.DurationMinutes != nil {
			minutes = *task.DurationMinutes
		}
		portion, ok := intersect(day, scheduleInterval{*task.StartsAt, task.StartsAt.Add(time.Duration(minutes) * time.Minute)})
		if !ok {
			continue
		}
		busy = append(busy, portion)
		taskTime += portion.length()
		schedule.Blocks = append(schedule.Blocks, model.ScheduleBlock{
			Kind: "task", ID: "task-" + strconv.Itoa(task.ID), Title: task.Title,
			Start: portion.start, End: portion.end,
			ScheduleTask: &model.ScheduleTask{
				TaskID: task.ID, Pinned: task.Pinned, Estimated: task.DurationMinutes == nil, Done: task.Done,
			},
		})
	}
	schedule.TaskMinutes = int(taskTime / time.Minute)
	available := availableIntervals(day, loc, settings.Windows)
	var capacity time.Duration
	for _, interval := range subtract(available, fixed) {
		capacity += interval.length()
	}
	schedule.CapacityMinutes = min(settings.MaxTaskMinutes, max(0, int(capacity/time.Minute)-settings.ReserveMinutes))
	for i, interval := range subtract(available, busy) {
		schedule.Blocks = append(schedule.Blocks, model.ScheduleBlock{
			Kind: "free", ID: "free-" + strconv.Itoa(i), Start: interval.start, End: interval.end,
		})
	}
	if containsOverlap(busy) {
		schedule.Warnings = append(schedule.Warnings, "OVERLAP")
	}
	if taskTime > time.Duration(schedule.CapacityMinutes)*time.Minute {
		schedule.Warnings = append(schedule.Warnings, "OVER_CAPACITY")
	}
	slices.SortFunc(schedule.Blocks, func(a, b model.ScheduleBlock) int {
		if order := a.Start.Compare(b.Start); order != 0 {
			return order
		}
		return a.End.Compare(b.End)
	})
	return schedule, nil
}
