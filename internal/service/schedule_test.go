package service

import (
	"slices"
	"testing"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

func scheduleDate(t *testing.T, value string) model.Date {
	t.Helper()
	date, err := model.ParseDate(value)
	if err != nil {
		t.Fatal(err)
	}
	return date
}

func scheduleTime(t *testing.T, value string) time.Time {
	t.Helper()
	instant, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return instant
}

func TestScheduleOverlappingBusyIntervals(t *testing.T) {
	date := scheduleDate(t, "2026-11-27")
	settings := defaultPlanningSettings("Europe/Moscow")
	settings.Windows = []model.AvailabilityWindow{{Weekday: 5, Start: "09:00", End: "17:00"}}
	settings.MaxTaskMinutes = 480
	settings.ReserveMinutes = 30
	start := scheduleTime(t, "2026-11-27T10:30:00+03:00")
	in := storage.ScheduleInputs{
		Settings: settings,
		Tasks: []model.Task{
			{ID: 9, ScheduledFor: &date, Done: true, TaskTiming: model.TaskTiming{StartsAt: &start}},
			{ID: 10, ScheduledFor: &date},
		},
		Events: []model.FixedEvent{
			{ID: 1, Revision: 1, FixedEventInput: model.FixedEventInput{
				Title: "overnight", Start: scheduleTime(t, "2026-11-26T23:00:00+03:00"),
				End: scheduleTime(t, "2026-11-27T10:00:00+03:00"),
			}},
			{ID: 2, Revision: 1, FixedEventInput: model.FixedEventInput{
				Title: "overlap", Start: scheduleTime(t, "2026-11-27T09:30:00+03:00"),
				End: scheduleTime(t, "2026-11-27T10:15:00+03:00"),
			}},
		},
	}
	result, err := buildSchedule(date, in)
	if err != nil {
		t.Fatal(err)
	}
	if result.TaskMinutes != 30 || result.CapacityMinutes != 375 ||
		!slices.Equal(result.Warnings, []string{"OVERLAP"}) || !slices.Equal(result.UntimedTaskIDs, []int{10}) {
		t.Fatalf("unexpected summary: %+v", result)
	}
	if len(result.Blocks) != 5 {
		t.Fatalf("unexpected blocks: %+v", result.Blocks)
	}
	if first := result.Blocks[0]; first.Title != "overnight" || !first.Start.Equal(in.Events[0].Start) {
		t.Fatalf("event must preserve its original interval: %+v", first)
	}
	if free := result.Blocks[2]; free.Kind != "free" ||
		!free.Start.Equal(scheduleTime(t, "2026-11-27T10:15:00+03:00")) || !free.End.Equal(start) {
		t.Fatalf("overlap was not subtracted as a union: %+v", free)
	}
	if done := result.Blocks[3].ScheduleTask; done == nil || !done.Done || !done.Estimated {
		t.Fatalf("completed task lost its estimated historical interval: %+v", result.Blocks[3])
	}
	in.Events[0].Revision++
	refreshed, err := buildSchedule(date, in)
	if err != nil || refreshed.Revision == result.Revision {
		t.Fatalf("event edit did not invalidate snapshot: %v", err)
	}
}

func TestScheduleOnDSTDays(t *testing.T) {
	for _, tc := range []struct {
		date    string
		minutes int
	}{
		{"2026-03-29", 120}, // 01:00–04:00 contains a missing hour.
		{"2026-10-25", 240}, // The same window contains both occurrences of 02:00.
	} {
		t.Run(tc.date, func(t *testing.T) {
			date := scheduleDate(t, tc.date)
			settings := defaultPlanningSettings("Europe/Berlin")
			settings.ReserveMinutes = 0
			settings.Windows = []model.AvailabilityWindow{{Weekday: 7, Start: "01:00", End: "04:00"}}
			schedule, err := buildSchedule(date, storage.ScheduleInputs{Settings: settings})
			if err != nil || schedule.CapacityMinutes != tc.minutes || len(schedule.Blocks) != 1 {
				t.Fatalf("DST schedule: %+v, err=%v", schedule, err)
			}
		})
	}
}
