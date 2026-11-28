package service

import (
	"errors"
	"slices"
	"testing"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

func TestPlannerRanksAndPreservesBlocks(t *testing.T) {
	date := scheduleDate(t, "2026-11-27")
	now := scheduleTime(t, "2026-11-27T10:06:00Z")
	start := func(clock string) *time.Time { return ptrTo(scheduleTime(t, "2026-11-27T"+clock+":00Z")) }
	settings := defaultPlanningSettings("UTC")
	settings.ReserveMinutes = 20
	settings.MaxTaskMinutes = 150
	settings.Windows = []model.AvailabilityWindow{{Weekday: 5, Start: "09:00", End: "16:00"}}
	tasks := []model.Task{
		{ID: 1, Title: "low overdue", Priority: "low", DueDate: ptrTo(date.AddDays(-1))},
		{ID: 2, Title: "high no deadline", Priority: "high"},
		{ID: 3, Title: "later nonpinned", Priority: "low", ScheduledFor: &date,
			TaskTiming: model.TaskTiming{StartsAt: start("12:30"), DurationMinutes: ptrTo(30)}},
		{ID: 4, Title: "pinned", ScheduledFor: &date,
			TaskTiming: model.TaskTiming{StartsAt: start("13:30"), DurationMinutes: ptrTo(30), Pinned: true}},
		{ID: 5, Title: "started", ScheduledFor: &date,
			TaskTiming: model.TaskTiming{StartsAt: start("10:00"), DurationMinutes: ptrTo(30)}},
		{ID: 6, Title: "excluded", Priority: "high", TaskTiming: model.TaskTiming{ExcludeFromAutoPlan: true}},
		{ID: 7, Title: "other day", ScheduledFor: ptrTo(date.AddDays(1))},
	}
	in := storage.ScheduleInputs{Settings: settings, Tasks: tasks, Events: []model.FixedEvent{{
		ID: 1, FixedEventInput: model.FixedEventInput{Title: "lecture", Start: *start("11:00"), End: *start("12:00")},
	}}}
	full, err := makePlanContext(date, "full", now, in)
	if err != nil {
		t.Fatal(err)
	}
	fullPreview, fullTasks := offerPlan(full, settings.PlanningPreferences, date, now)
	if len(fullTasks) != 2 || fullTasks[0].ID != 1 || fullTasks[1].ID != 2 || fullPreview.TaskMinutes != 150 {
		t.Fatalf("full priorities or workload: %+v %+v", fullTasks, fullPreview)
	}
	if !slices.ContainsFunc(fullPreview.Blocks, func(b model.ScheduleBlock) bool {
		return b.ScheduleTask != nil && b.TaskID == 3 && b.Start.Equal(*start("12:30"))
	}) {
		t.Fatal("full preview displaced an existing interval")
	}

	remaining, err := makePlanContext(date, "remaining", now, in)
	if err != nil {
		t.Fatal(err)
	}
	preview, proposed := offerPlan(remaining, settings.PlanningPreferences, date, now)
	if len(proposed) != 3 || proposed[0].ID != 1 || proposed[1].ID != 2 || proposed[2].ID != 3 ||
		len(remaining.movable) != 1 || preview.TaskMinutes != 150 {
		t.Fatalf("remaining candidates: %+v; %+v", proposed, preview)
	}
	token := previewToken{Tasks: proposed}
	placements, err := validatePlacements(remaining, settings.PlanningPreferences, token,
		[]model.PlanEdit{{TaskID: 3, Action: "exclude"}}, now)
	if err != nil || len(placements) != 3 || placements[2].TaskID != 3 || placements[2].Start != nil {
		t.Fatalf("excluding a movable task should clear its future slot only: %+v (%v)", placements, err)
	}
	_, err = validatePlacements(remaining, settings.PlanningPreferences, token,
		[]model.PlanEdit{{TaskID: 1, Action: "place", Start: start("11:15"), Pinned: ptrTo(false)}}, now)
	if !errors.Is(err, model.ErrPlanPlacementConflict) {
		t.Fatalf("overlap was not rejected: %v", err)
	}
	_, err = validatePlacements(remaining, settings.PlanningPreferences, token, nil, *start("12:30"))
	if !errors.Is(err, model.ErrPlanConflict) {
		t.Fatalf("stale confirmation unexpectedly succeeded: %v", err)
	}
}

func TestPlannerRespectsBreakAcrossWindows(t *testing.T) {
	date := scheduleDate(t, "2026-11-27")
	now := scheduleTime(t, "2026-11-27T09:00:00Z")
	settings := defaultPlanningSettings("UTC")
	settings.ReserveMinutes = 0
	settings.Windows = []model.AvailabilityWindow{
		{Weekday: 5, Start: "10:00", End: "10:30"},
		{Weekday: 5, Start: "10:35", End: "11:30"},
	}
	in := storage.ScheduleInputs{Settings: settings, Tasks: []model.Task{
		{ID: 1, Position: 1}, {ID: 2, Position: 2},
	}}
	env, err := makePlanContext(date, "full", now, in)
	if err != nil {
		t.Fatal(err)
	}
	_, proposed := offerPlan(env, settings.PlanningPreferences, date, now)
	if len(proposed) != 2 || proposed[1].Start != scheduleTime(t, "2026-11-27T10:40:00Z").Unix() {
		t.Fatalf("break did not extend to the second window: %+v", proposed)
	}
	if _, err := validatePlacements(env, settings.PlanningPreferences, previewToken{Tasks: proposed}, nil, now); err != nil {
		t.Fatalf("server rejected its own offer: %v", err)
	}
}

func TestPlannerPreviewTokenBoundToOwner(t *testing.T) {
	p := NewPlanner(nil, time.UTC)
	id, err := p.sign(previewToken{UserID: 1, Date: scheduleDate(t, "2026-11-27")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.parse(id, 1); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		token string
		owner int
	}{{id, 2}, {id + "\n", 1}, {"x" + id, 1}} {
		if _, err := p.parse(test.token, test.owner); !errors.Is(err, model.ErrPlanConflict) {
			t.Fatalf("unexpected token acceptance: %v", err)
		}
	}
}

func TestPlannerHandlesClosedAndOverloadedDays(t *testing.T) {
	date := scheduleDate(t, "2026-11-27")
	now := scheduleTime(t, "2026-11-27T09:00:00Z")
	settings := defaultPlanningSettings("UTC")
	start := scheduleTime(t, "2026-11-27T10:00:00Z")
	in := storage.ScheduleInputs{Settings: settings, Tasks: []model.Task{
		{ID: 1, Title: "existing appointment", ScheduledFor: &date,
			TaskTiming: model.TaskTiming{StartsAt: &start, DurationMinutes: ptrTo(30)}},
		{ID: 2, Title: "pending"},
	}}
	env, err := makePlanContext(date, "full", now, in)
	if err != nil {
		t.Fatal(err)
	}
	preview, proposals := offerPlan(env, settings.PlanningPreferences, date, now)
	if len(proposals) != 0 || preview.TaskMinutes != 30 ||
		!slices.Equal(preview.Warnings, []string{"OVER_CAPACITY"}) || len(preview.Unplaced) != 1 ||
		preview.Unplaced[0].Code != "NO_CAPACITY" {
		t.Fatalf("closed-day preview displaced existing work or offered a new slot: %+v", preview)
	}
}
