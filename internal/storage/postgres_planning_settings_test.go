package storage

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"todo/internal/model"
)

func TestPostgresPlanningSettings(t *testing.T) {
	ctx := context.Background()
	db := openTestSchema(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepo(db)
	alice, err := repo.CreateUser(ctx, "settings-alice", "")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := repo.CreateUser(ctx, "settings-bob", "")
	if err != nil {
		t.Fatal(err)
	}
	settings := model.PlanningSettings{
		Revision: "0",
		PlanningPreferences: model.PlanningPreferences{
			Zone: "Europe/Moscow", Windows: []model.AvailabilityWindow{{Weekday: 1, Start: "09:00", End: "10:00"}},
			DefaultMinutes: 30, MaxTaskMinutes: 300,
		},
	}

	// Simultaneous first saves and simultaneous updates must each have one winner.
	for _, next := range []string{"1", "2"} {
		var writers sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 2)
		for range 2 {
			writers.Go(func() {
				<-start
				_, err := repo.SavePlanningSettings(ctx, alice.ID, settings)
				results <- err
			})
		}
		close(start)
		writers.Wait()
		close(results)
		var successes, conflicts int
		for err := range results {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, model.ErrPlanningSettingsConflict):
				conflicts++
			default:
				t.Fatal(err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("revision %s: %d successes, %d conflicts", settings.Revision, successes, conflicts)
		}
		settings.Revision = next
		actual, found, err := repo.LoadPlanningSettings(ctx, alice.ID)
		if err != nil || !found || !reflect.DeepEqual(actual, settings) {
			t.Fatalf("stored settings: %+v, found=%v, err=%v", actual, found, err)
		}
	}
	if _, found, err := repo.LoadPlanningSettings(ctx, bob.ID); found || err != nil {
		t.Fatalf("second user's settings: found=%v, err=%v", found, err)
	}
	if _, err := repo.SavePlanningSettings(ctx, bob.ID, settings); !errors.Is(err, model.ErrPlanningSettingsConflict) {
		t.Fatalf("existing revision must not create a second user's row: %v", err)
	}
}
