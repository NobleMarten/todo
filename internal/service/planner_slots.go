package service

import (
	"fmt"
	"slices"
	"strconv"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

type planContext struct {
	day               scheduleInterval
	snapshot          model.Schedule
	available         []scheduleInterval
	protected         []model.ScheduleBlock
	busy              []scheduleInterval
	candidates        []model.Task
	excluded          []model.PlanReason
	movable           []model.Task
	preservedTaskTime time.Duration
}

func taskMinutes(task model.Task, settings model.PlanningPreferences) int {
	if task.DurationMinutes != nil {
		return *task.DurationMinutes
	}
	return settings.DefaultMinutes
}

func makePlanContext(date model.Date, mode string, generated time.Time, in storage.ScheduleInputs) (planContext, error) {
	snapshot, err := buildSchedule(date, in)
	if err != nil {
		return planContext{}, err
	}
	loc, err := time.LoadLocation(in.Settings.Zone)
	if err != nil {
		return planContext{}, err
	}
	day := scheduleInterval{startOfLocalDay(date, loc), startOfLocalDay(date.AddDays(1), loc)}
	env := planContext{day: day, snapshot: snapshot, available: availableIntervals(day, loc, in.Settings.Windows)}
	movable := make(map[int]bool)
	for _, task := range in.Tasks {
		if task.Done || task.ParentID != nil ||
			(task.ScheduledFor != nil && *task.ScheduledFor != date) {
			continue
		}
		if task.ExcludeFromAutoPlan {
			if task.StartsAt == nil {
				env.excluded = append(env.excluded, model.PlanReason{TaskID: task.ID, Code: "EXCLUDED_BY_USER", Title: task.Title})
			}
			continue
		}
		if task.StartsAt != nil {
			if mode != "remaining" || task.Pinned || task.ScheduledFor == nil ||
				!task.StartsAt.After(generated) || task.StartsAt.Before(day.start) ||
				task.StartsAt.Add(time.Duration(taskMinutes(task, in.Settings.PlanningPreferences))*time.Minute).After(day.end) {
				continue
			}
			movable[task.ID] = true
			env.movable = append(env.movable, task)
		}
		env.candidates = append(env.candidates, task)
	}
	gap := time.Duration(in.Settings.BreakMinutes) * time.Minute
	for _, block := range snapshot.Blocks {
		switch block.Kind {
		case "free":
			continue
		case "task":
			if movable[block.TaskID] {
				continue
			}
			env.preservedTaskTime += block.End.Sub(block.Start)
			env.busy = append(env.busy, scheduleInterval{block.Start.Add(-gap), block.End.Add(gap)})
		case "event":
			env.busy = append(env.busy, scheduleInterval{block.Start, block.End})
		}
		env.protected = append(env.protected, block)
	}
	return env, nil
}

func candidateUrgency(task model.Task, date model.Date) int {
	switch {
	case task.DueDate != nil && task.DueDate.Before(date):
		return 0
	case task.DueDate != nil && *task.DueDate == date:
		return 1
	case task.DueDate != nil:
		return 2
	default:
		return 3
	}
}

func rankCandidates(tasks []model.Task, date model.Date) {
	priority := map[string]int{"high": 0, "medium": 1, "low": 2}
	slices.SortFunc(tasks, func(a, b model.Task) int {
		if order := candidateUrgency(a, date) - candidateUrgency(b, date); order != 0 {
			return order
		}
		if a.DueDate != nil && b.DueDate != nil && *a.DueDate != *b.DueDate {
			if a.DueDate.Before(*b.DueDate) {
				return -1
			}
			return 1
		}
		if order := priority[a.Priority] - priority[b.Priority]; order != 0 {
			return order
		}
		if a.ScheduledFor != nil && b.ScheduledFor == nil {
			return -1
		}
		if a.ScheduledFor == nil && b.ScheduledFor != nil {
			return 1
		}
		if order := a.Position - b.Position; order != 0 {
			return order
		}
		return a.ID - b.ID
	})
}

func offerPlan(env planContext, settings model.PlanningPreferences, date model.Date, now time.Time) (model.PlanPreview, []proposedTask) {
	result := model.PlanPreview{
		Blocks:  append([]model.ScheduleBlock{}, env.protected...),
		Reasons: []model.PlanReason{}, Unplaced: append([]model.PlanReason{}, env.excluded...),
		Warnings: []string{}, CapacityMinutes: env.snapshot.CapacityMinutes,
	}
	if env.preservedTaskTime > time.Duration(result.CapacityMinutes)*time.Minute {
		result.Warnings = append(result.Warnings, "OVER_CAPACITY")
	}
	// Existing manual overlaps stay visible as warnings; the planner creates none.
	protected := make([]scheduleInterval, 0, len(env.protected))
	for _, block := range env.protected {
		protected = append(protected, scheduleInterval{block.Start, block.End})
	}
	if containsOverlap(protected) {
		result.Warnings = append(result.Warnings, "OVERLAP")
	}
	budget := time.Duration(result.CapacityMinutes)*time.Minute - env.preservedTaskTime
	free := subtract(env.available, env.busy)
	for i := range free {
		if !free[i].start.After(now) {
			free[i].start = now.Add(time.Second)
		}
		free[i].start = free[i].start.Add(time.Minute - time.Nanosecond).Truncate(time.Minute)
	}
	gap := time.Duration(settings.BreakMinutes) * time.Minute
	rankCandidates(env.candidates, date)
	var placements []proposedTask
	var planned time.Duration
	for _, task := range env.candidates {
		duration := time.Duration(taskMinutes(task, settings)) * time.Minute
		if duration > budget {
			result.Unplaced = append(result.Unplaced, model.PlanReason{TaskID: task.ID, Code: "NO_CAPACITY", Title: task.Title, HadSlot: task.StartsAt != nil})
			continue
		}
		index := slices.IndexFunc(free, func(slot scheduleInterval) bool { return slot.length() >= duration })
		if index < 0 {
			result.Unplaced = append(result.Unplaced, model.PlanReason{TaskID: task.ID, Code: "NO_SLOT", Title: task.Title, HadSlot: task.StartsAt != nil})
			continue
		}
		start := free[index].start
		end := start.Add(duration)
		result.Blocks = append(result.Blocks, model.ScheduleBlock{
			Kind: "task", ID: "proposal-" + strconv.Itoa(task.ID), Title: task.Title, Start: start, End: end,
			ScheduleTask: &model.ScheduleTask{TaskID: task.ID, Estimated: task.DurationMinutes == nil},
		})
		reason := "PRIORITY"
		if candidateUrgency(task, date) <= 1 {
			reason = "UPCOMING_DEADLINE"
		}
		result.Reasons = append(result.Reasons, model.PlanReason{TaskID: task.ID, Code: reason, HadSlot: task.StartsAt != nil})
		placements = append(placements, proposedTask{ID: task.ID, Start: start.Unix()})
		protected = append(protected, scheduleInterval{start, end})
		planned += duration
		budget -= duration
		free = subtract(free, []scheduleInterval{{start.Add(-gap), end.Add(gap)}})
	}
	for i, window := range subtract(env.available, protected) {
		result.Blocks = append(result.Blocks, model.ScheduleBlock{
			Kind: "free", ID: "preview-free-" + strconv.Itoa(i), Start: window.start, End: window.end,
		})
	}
	result.TaskMinutes = int((env.preservedTaskTime + planned) / time.Minute)
	slices.SortStableFunc(result.Blocks, func(a, b model.ScheduleBlock) int { return a.Start.Compare(b.Start) })
	return result, placements
}

func validatePlacements(env planContext, settings model.PlanningPreferences, token previewToken, edits []model.PlanEdit, now time.Time) ([]model.PlanPlacement, error) {
	tasks := make(map[int]model.Task, len(env.candidates))
	for _, task := range env.candidates {
		tasks[task.ID] = task
	}
	placements := make(map[int]model.PlanPlacement, len(token.Tasks))
	for _, task := range token.Tasks {
		start := time.Unix(task.Start, 0).UTC()
		placements[task.ID] = model.PlanPlacement{TaskID: task.ID, Start: &start}
	}
	seen := make(map[int]bool, len(edits))
	for _, edit := range edits {
		if _, ok := placements[edit.TaskID]; !ok || seen[edit.TaskID] {
			return nil, fmt.Errorf("%w: edits must refer to offered tasks once", model.ErrInvalidPlan)
		}
		seen[edit.TaskID] = true
		if edit.Action == "exclude" {
			delete(placements, edit.TaskID)
		} else {
			placements[edit.TaskID] = model.PlanPlacement{TaskID: edit.TaskID, Start: edit.Start, Pinned: *edit.Pinned}
		}
	}

	result := make([]model.PlanPlacement, 0, len(placements)+len(env.movable))
	for _, placement := range placements {
		result = append(result, placement)
	}
	slices.SortFunc(result, func(a, b model.PlanPlacement) int { return a.Start.Compare(*b.Start) })
	free := subtract(env.available, env.busy)
	var used time.Duration
	budget := time.Duration(env.snapshot.CapacityMinutes)*time.Minute - env.preservedTaskTime
	gap := time.Duration(settings.BreakMinutes) * time.Minute
	var earliest time.Time
	for i := range result {
		placement := &result[i]
		task, ok := tasks[placement.TaskID]
		if !ok || placement.Start.Before(now) {
			return nil, model.ErrPlanConflict
		}
		if placement.Start.Before(earliest) || !placement.Start.Equal(placement.Start.Truncate(time.Minute)) {
			return nil, model.ErrPlanPlacementConflict
		}
		minutes := taskMinutes(task, settings)
		duration := time.Duration(minutes) * time.Minute
		end := placement.Start.Add(duration)
		if !slices.ContainsFunc(free, func(slot scheduleInterval) bool {
			return !placement.Start.Before(slot.start) && !end.After(slot.end)
		}) {
			return nil, model.ErrPlanPlacementConflict
		}
		used += duration
		if used > budget {
			return nil, model.ErrPlanPlacementConflict
		}
		earliest = end.Add(gap)
		if placement.Pinned && task.DurationMinutes == nil {
			placement.DurationMinutes = &minutes
		}
	}
	for _, task := range env.movable {
		if !task.StartsAt.After(now) {
			return nil, model.ErrPlanConflict
		}
		if _, placed := placements[task.ID]; !placed {
			result = append(result, model.PlanPlacement{TaskID: task.ID})
		}
	}
	return result, nil
}
