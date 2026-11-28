package transport

import (
	"net/http"
	"strconv"
	"testing"
	"time"
	"todo/internal/model"
	"todo/internal/service"
	"todo/internal/storage"
)

func TestTaskTimingHTTP(t *testing.T) {
	h, _ := newTestServer(t)
	for _, body := range []string{
		`{"title":"start without date","starts_at":"2026-11-28T10:00:00+03:00"}`,
		`{"title":"wrong day","scheduled_for":"2026-11-28","starts_at":"2026-11-29T10:00:00+03:00"}`,
		`{"title":"wrong offset","scheduled_for":"2026-11-28","starts_at":"2026-11-28T10:00:00+02:00"}`,
		`{"title":"bad duration","duration_minutes":0}`,
		`{"title":"incomplete pin","pinned":true}`,
		`{"title":"bad timestamp","starts_at":"tomorrow"}`,
		`{"title":"bad offset syntax","scheduled_for":"2026-11-28","starts_at":"2026-11-28T10:00:00+02:60"}`,
	} {
		do(t, h, "POST", "/tasks", body).expect(t, 400, "INVALID_INPUT")
	}
	res := do(t, h, "POST", "/tasks", `{"title":"timed","scheduled_for":"2026-11-28","due_date":"2026-12-01","starts_at":"2026-11-28T10:00:00+03:00","duration_minutes":45,"pinned":true,"exclude_from_auto_plan":true,"repeat":"daily"}`)
	res.expect(t, 201, "")
	var task model.Task
	res.decode(t, &task)
	path := "/tasks/" + strconv.Itoa(task.ID)
	if !task.Pinned || task.StartsAt == nil || task.DurationMinutes == nil || *task.DurationMinutes != 45 {
		t.Fatalf("invalid created task: %+v", task)
	}

	do(t, h, "PATCH", path, `{"duration_minutes":50}`).expect(t, 400, "INVALID_INPUT")
	patch := func(body string) model.Task {
		t.Helper()
		res := do(t, h, "PATCH", path, body)
		res.expect(t, 200, "")
		var result model.Task
		res.decode(t, &result)
		return result
	}
	rev := func(task model.Task) string { return strconv.FormatInt(task.Revision, 10) }
	same := patch(`{"scheduled_for":"2026-11-28"}`)
	if !same.Pinned || same.StartsAt == nil {
		t.Fatal("resending the date must preserve the interval")
	}
	do(t, h, "PATCH", path, `{"revision":"`+rev(task)+`","duration_minutes":20}`).expect(t, 409, "CONFLICT")
	moved := patch(`{"scheduled_for":"2026-11-29"}`)
	if moved.Pinned || moved.StartsAt != nil || moved.DurationMinutes == nil || *moved.DurationMinutes != 45 ||
		moved.DueDate == nil || moved.DueDate.String() != "2026-12-01" {
		t.Fatalf("legacy move should clear the slot and preserve duration and deadline: %+v", moved)
	}
	assigned := patch(`{"revision":"` + rev(moved) + `","scheduled_for":"2026-11-30","starts_at":"2026-11-30T09:00:00+03:00","pinned":true}`)
	if !assigned.Pinned || assigned.StartsAt == nil || assigned.ScheduledFor.String() != "2026-11-30" {
		t.Fatalf("atomic move failed: %+v", assigned)
	}
	cleared := patch(`{"revision":"` + rev(assigned) + `","duration_minutes":null}`)
	if cleared.Pinned || cleared.StartsAt == nil || cleared.DurationMinutes != nil {
		t.Fatalf("duration clear failed: %+v", cleared)
	}
	patch(`{"revision":"` + rev(cleared) + `","duration_minutes":45,"pinned":true}`)
	done := patch(`{"done":true}`)
	if !done.Pinned || done.StartsAt == nil || done.Repeat != nil {
		t.Fatalf("completion must retain timing history: %+v", done)
	}
	var list ListTasksResponse
	do(t, h, "GET", "/tasks", "").decode(t, &list)
	if len(list.Items) != 1 {
		t.Fatalf("expected one repeat copy, have %d", len(list.Items))
	}
	next := list.Items[0]
	if next.StartsAt != nil || next.Pinned || next.DurationMinutes == nil || *next.DurationMinutes != 45 || !next.ExcludeFromAutoPlan {
		t.Fatalf("repeat timing inheritance failed: %+v", next)
	}
}

func TestTaskTimingUsesUserZone(t *testing.T) {
	repo := &storage.FakeRepo{}
	settings := service.NewPlanningSettingsService(planningSettingsMemory{
		testUser.ID: model.PlanningSettings{PlanningPreferences: model.PlanningPreferences{Zone: "Europe/Berlin"}},
	}, time.UTC)
	h := NewRouter(NewHandler(service.NewTaskService(repo, repo, time.UTC, settings), nil, nil))
	for _, tt := range []struct {
		name, date, start string
		status            int
	}{
		{"spring gap", "2026-03-29", "2026-03-29T02:30:00+01:00", http.StatusBadRequest},
		{"spring gap other offset", "2026-03-29", "2026-03-29T02:30:00+02:00", http.StatusBadRequest},
		{"fall earlier", "2026-10-25", "2026-10-25T02:30:00+02:00", http.StatusCreated},
		{"fall later", "2026-10-25", "2026-10-25T02:30:00+01:00", http.StatusCreated},
		{"fall wrong offset", "2026-10-25", "2026-10-25T02:30:00Z", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			do(t, h, "POST", "/tasks", `{"title":"DST","scheduled_for":"`+tt.date+`","starts_at":"`+tt.start+`"}`).
				expect(t, tt.status, "")
		})
	}
}
