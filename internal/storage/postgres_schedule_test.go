package storage

import (
	"errors"
	"sync"
	"testing"
	"time"
	"todo/internal/model"
)

func TestPostgresFixedEventConcurrencyAndOwnership(t *testing.T) {
	ctx := t.Context()
	db := openTestSchema(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepo(db)
	bob, err := repo.CreateUser(ctx, "event-bob", "")
	if err != nil {
		t.Fatal(err)
	}
	start := d0.Time(time.UTC).Add(time.Hour)
	input := model.FixedEventInput{Title: "Event", Start: start, End: start.Add(time.Hour)}
	type result struct {
		event model.FixedEvent
		err   error
	}
	results := make(chan result, 2)
	begin := make(chan struct{})
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			<-begin
			event, err := repo.CreateFixedEvent(ctx, u1, "same-key", input)
			results <- result{event, err}
		})
	}
	close(begin)
	workers.Wait()
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.event.ID != second.event.ID {
		t.Fatalf("parallel idempotent requests did not replay: %+v %+v", first, second)
	}
	event := first.event
	rejected := input
	rejected.Title = "Different payload"
	if _, err := repo.CreateFixedEvent(ctx, u1, "same-key", rejected); !errors.Is(err, model.ErrFixedEventKeyConflict) {
		t.Fatalf("expected key conflict: %v", err)
	}
	if _, err := repo.GetFixedEvent(ctx, bob.ID, event.ID); !errors.Is(err, model.ErrFixedEventNotFound) {
		t.Fatalf("expected another owner to see 404: %v", err)
	}
	if err := repo.DeleteFixedEvent(ctx, bob.ID, event.ID, event.Revision); !errors.Is(err, model.ErrFixedEventNotFound) {
		t.Fatalf("another owner must not delete the event: %v", err)
	}

	event.Title = "Edited"
	saved, err := repo.UpdateFixedEvent(ctx, u1, event)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteFixedEvent(ctx, u1, event.ID, event.Revision); !errors.Is(err, model.ErrFixedEventConflict) {
		t.Fatalf("expected stale delete to fail: %v", err)
	}
	snapshot, err := repo.LoadScheduleInputs(ctx, u1, d0)
	if err != nil || len(snapshot.Events) != 1 || snapshot.Events[0].Title != "Edited" {
		t.Fatalf("updated event missing from schedule: %+v (%v)", snapshot.Events, err)
	}
	if err := repo.DeleteFixedEvent(ctx, u1, saved.ID, saved.Revision); err != nil {
		t.Fatal(err)
	}
	replay, err := repo.CreateFixedEvent(ctx, u1, "same-key", input)
	if err != nil || replay.ID != event.ID || replay.Title != input.Title {
		t.Fatalf("retry after deletion must replay original response: %+v (%v)", replay, err)
	}
	snapshot, err = repo.LoadScheduleInputs(ctx, u1, d0)
	if err != nil || len(snapshot.Events) != 0 {
		t.Fatalf("retry recreated a deleted event: %+v (%v)", snapshot.Events, err)
	}
}
