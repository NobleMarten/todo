package transport

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
	"testing"
	"time"
	"todo/internal/model"
	"todo/internal/service"
)

// The HTTP tests are sequential. The PostgreSQL test covers concurrent changes.
type planningSettingsMemory map[int]model.PlanningSettings

func (m planningSettingsMemory) LoadPlanningSettings(_ context.Context, userID int) (model.PlanningSettings, bool, error) {
	settings, found := m[userID]
	return settings, found, nil
}

func (m planningSettingsMemory) SavePlanningSettings(_ context.Context, userID int, settings model.PlanningSettings) (model.PlanningSettings, error) {
	revision, err := strconv.Atoi(settings.Revision)
	if err != nil {
		return model.PlanningSettings{}, err
	}
	settings.Revision = strconv.Itoa(revision + 1)
	m[userID] = settings
	return settings, nil
}

func TestPlanningSettingsHTTP(t *testing.T) {
	mux := http.NewServeMux()
	repo := planningSettingsMemory{}
	RegisterPlanningSettings(mux, service.NewPlanningSettingsService(repo, time.UTC))
	const path = "/day/settings"

	serve(mux, newAnonReq("GET", path, "")).expect(t, 401, "UNAUTHORIZED")
	serve(mux, newAnonReq("PATCH", path, `{"revision":"0","zone":"UTC"}`)).expect(t, 401, "UNAUTHORIZED")

	var actual model.PlanningSettings
	res := do(t, mux, "GET", path, "")
	res.expect(t, 200, "")
	res.decode(t, &actual)
	if actual.Revision != "0" || actual.Zone != "UTC" || actual.Windows == nil || len(actual.Windows) != 0 ||
		actual.DefaultMinutes != 30 || actual.MaxTaskMinutes != 300 || actual.BreakMinutes != 10 ||
		actual.ReserveMinutes != 40 || len(repo) != 0 {
		t.Fatalf("unexpected defaults: %+v", actual)
	}

	for _, tt := range []struct{ name, body, code string }{
		{"unknown key", `{"revision":"0","user_id":123,"zone":"UTC"}`, "INVALID_BODY"},
		{"trailing document", `{"revision":"0","zone":"UTC"}{}`, "INVALID_BODY"},
		{"null body", `null`, "INVALID_BODY"},
		{"missing revision", `{"zone":"UTC"}`, "INVALID_INPUT"},
		{"invalid revision", `{"revision":"00","zone":"UTC"}`, "INVALID_INPUT"},
		{"no fields", `{"revision":"0"}`, "NOTHING_TO_UPDATE"},
		{"unknown zone", `{"revision":"0","zone":"Europe/Imaginary"}`, "INVALID_INPUT"},
		{"local zone", `{"revision":"0","zone":"Local"}`, "INVALID_INPUT"},
		{"null windows", `{"revision":"0","windows":null}`, "INVALID_INPUT"},
		{"noncanonical time", `{"revision":"0","windows":[{"weekday":1,"start":"9:00","end":"10:00"}]}`, "INVALID_INPUT"},
		{"invalid weekday", `{"revision":"0","windows":[{"weekday":0,"start":"09:00","end":"10:00"}]}`, "INVALID_INPUT"},
		{"overnight window", `{"revision":"0","windows":[{"weekday":1,"start":"22:00","end":"07:00"}]}`, "INVALID_INPUT"},
		{"overlapping windows", `{"revision":"0","windows":[{"weekday":1,"start":"10:00","end":"12:00"},{"weekday":1,"start":"09:00","end":"11:00"}]}`, "INVALID_INPUT"},
		{"null number", `{"revision":"0","break_minutes":null}`, "INVALID_INPUT"},
		{"zero default", `{"revision":"0","default_minutes":0}`, "INVALID_INPUT"},
		{"out of range", `{"revision":"0","reserve_minutes":1441}`, "INVALID_INPUT"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			do(t, mux, "PATCH", path, tt.body).expect(t, 400, tt.code)
		})
	}
	if len(repo) != 0 {
		t.Fatal("an invalid request persisted settings")
	}

	res = do(t, mux, "PATCH", path, `{"revision":"0","zone":"Europe/Moscow","max_task_minutes":0,"windows":[
		{"weekday":7,"start":"09:00","end":"10:00"},
		{"weekday":1,"start":"11:00","end":"12:00"},
		{"weekday":1,"start":"10:00","end":"11:00"}
	]}`)
	res.expect(t, 200, "")
	res.decode(t, &actual)
	wantWindows := []model.AvailabilityWindow{
		{Weekday: 1, Start: "10:00", End: "11:00"},
		{Weekday: 1, Start: "11:00", End: "12:00"},
		{Weekday: 7, Start: "09:00", End: "10:00"},
	}
	if actual.Revision != "1" || actual.Zone != "Europe/Moscow" || actual.MaxTaskMinutes != 0 ||
		actual.DefaultMinutes != 30 || !reflect.DeepEqual(actual.Windows, wantWindows) {
		t.Fatalf("unexpected first update: %+v", actual)
	}

	do(t, mux, "PATCH", path, `{"revision":"0","zone":"UTC"}`).expect(t, 409, "CONFLICT")
	res = do(t, mux, "PATCH", path, `{"revision":"1","windows":[]}`)
	res.expect(t, 200, "")
	res.decode(t, &actual)
	if actual.Revision != "2" || actual.Zone != "Europe/Moscow" || actual.Windows == nil || len(actual.Windows) != 0 {
		t.Fatalf("unexpected partial update: %+v", actual)
	}
}
