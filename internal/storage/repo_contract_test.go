package storage

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"todo/internal/model"
)

// Один и тот же сценарий гоняется на FakeRepo и на PostgresRepo: так тесты сервиса
// на фейке проверяют то же поведение, что и SQL. Postgres — только при TEST_DB_URL.

type fullRepo interface {
	TaskRepo
	ProjectRepo
	UserRepo
}

// u1 — пользователь, которого миграция 00008 заводит под существующие данные (в фейке — просто id).
const u1 = 1

func TestRepoContract_Fake(t *testing.T) {
	// владелец u1 — как его заводит миграция 00008 в базе
	runContract(t, func(t *testing.T) fullRepo {
		return &FakeRepo{Users: []model.User{{ID: u1, Login: "noblemarten"}}}
	})
}

func TestRepoContract_Postgres(t *testing.T) {
	runContract(t, func(t *testing.T) fullRepo {
		db := openTestSchema(t)
		if err := Migrate(db); err != nil {
			t.Fatal(err)
		}
		return NewPostgresRepo(db)
	})
}

var d0 = model.NewDate(2026, 9, 21)

func ptr[T any](v T) *T { return &v }

func mustCreate(t *testing.T, r fullRepo, nt NewTask) model.Task {
	t.Helper()
	if nt.Priority == "" {
		nt.Priority = "low"
	}
	task, err := r.CreateTask(t.Context(), u1, nt)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func ids(tasks []model.Task) []int {
	out := make([]int, len(tasks))
	for i, t := range tasks {
		out[i] = t.ID
	}
	return out
}

func runContract(t *testing.T, newRepo func(t *testing.T) fullRepo) {
	t.Run("timing moves and concurrent revisions", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		start := d0.Time(time.UTC).Add(10 * time.Hour)
		task := mustCreate(t, r, NewTask{
			Title: "timed", ScheduledFor: &d0,
			TaskTiming: model.TaskTiming{StartsAt: &start, DurationMinutes: ptr(45), Pinned: true},
		})
		if err := r.PlanDay(ctx, u1, d0, []int{task.ID}, nil); err != nil {
			t.Fatal(err)
		}
		same, err := r.GetTask(ctx, u1, task.ID)
		if err != nil || !same.Pinned || same.StartsAt == nil || !same.StartsAt.Equal(start) {
			t.Fatalf("same-day plan lost timing: %+v (%v)", same, err)
		}

		next := d0.AddDays(1)
		if err := r.PlanDay(ctx, u1, next, []int{task.ID}, nil); err != nil {
			t.Fatal(err)
		}
		moved, err := r.GetTask(ctx, u1, task.ID)
		if err != nil || moved.StartsAt != nil || moved.Pinned || !eqPtr(moved.DurationMinutes, 45) {
			t.Fatalf("bulk move must clear slot and preserve duration: %+v (%v)", moved, err)
		}

		begin := make(chan struct{})
		results := make(chan error, 2)
		var writers sync.WaitGroup
		for _, minutes := range []int{30, 60} {
			writers.Go(func() {
				<-begin
				_, err := r.PatchTask(ctx, u1, task.ID, TaskPatch{ExpectedRevision: &moved.Revision,
					DurationMinutes: model.Opt[int]{Set: true, Value: &minutes}})
				results <- err
			})
		}
		close(begin)
		writers.Wait()
		close(results)
		var successes, conflicts int
		for err := range results {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, model.ErrTaskRevisionConflict):
				conflicts++
			default:
				t.Fatal(err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("want one save and one conflict, got %d and %d", successes, conflicts)
		}
	})
	t.Run("repeat copy rolls back with completion", func(t *testing.T) {
		r := newRepo(t)
		task := mustCreate(t, r, NewTask{Title: "original", Repeat: ptr("daily")})
		_, err := r.PatchTask(t.Context(), u1, task.ID, TaskPatch{
			Done: ptr(true), Repeat: model.Opt[string]{Set: true},
			NextOccurrence: func(model.Task) NewTask {
				return NewTask{Title: "next", Priority: "low", ProjectID: ptr(-1)}
			},
		})
		if err == nil {
			t.Fatal("expected copy insertion to fail")
		}
		got, err := r.GetTask(t.Context(), u1, task.ID)
		if err != nil || got.Done || !eqPtr(got.Repeat, "daily") || got.Revision != task.Revision {
			t.Fatalf("completion was not rolled back: %+v (%v)", got, err)
		}
	})

	t.Run("users are isolated", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		other, err := r.CreateUser(ctx, "girlfriend", "")
		if err != nil {
			t.Fatal(err)
		}
		u2 := other.ID

		p1, err := r.CreateProject(ctx, u1, "мой", "#6AA6FF")
		if err != nil {
			t.Fatal(err)
		}
		mine := mustCreate(t, r, NewTask{Title: "моя", ProjectID: &p1.ID, ScheduledFor: &d0})
		sub := mustCreate(t, r, NewTask{Title: "моя подзадача", ParentID: &mine.ID})
		theirs, err := r.CreateTask(ctx, u2, NewTask{Title: "её", Priority: "low", ScheduledFor: &d0})
		if err != nil {
			t.Fatal(err)
		}

		// списки и выборки — только свои
		items, total, err := r.ListTasks(ctx, u2, TaskQuery{})
		if err != nil || total != 1 || !slices.Equal(ids(items), []int{theirs.ID}) {
			t.Fatalf("u2 видит %v (total %d, %v)", ids(items), total, err)
		}
		if ps, _ := r.ListProjects(ctx, u2, true, d0); len(ps) != 0 {
			t.Fatalf("u2 видит списки u1: %+v", ps)
		}
		// позиции считаются внутри пользователя
		if theirs.Position != 1 {
			t.Fatalf("первая задача u2 на позиции %d", theirs.Position)
		}

		// чужое — «не найдено», и ничего не меняется
		if _, err := r.GetTask(ctx, u2, mine.ID); err != model.ErrNotFound {
			t.Fatalf("GetTask чужой: %v", err)
		}
		if subs, _ := r.Subtasks(ctx, u2, mine.ID); len(subs) != 0 {
			t.Fatalf("Subtasks чужой: %v", ids(subs))
		}
		if _, err := r.PatchTask(ctx, u2, mine.ID, TaskPatch{Title: ptr("взлом")}); err != model.ErrNotFound {
			t.Fatalf("PatchTask чужой: %v", err)
		}
		if err := r.DeleteTask(ctx, u2, mine.ID); err != model.ErrNotFound {
			t.Fatalf("DeleteTask чужой: %v", err)
		}
		if _, err := r.GetProject(ctx, u2, p1.ID); err != model.ErrProjectNotFound {
			t.Fatalf("GetProject чужой: %v", err)
		}
		if _, err := r.PatchProject(ctx, u2, p1.ID, ProjectPatch{Name: ptr("взлом")}); err != model.ErrProjectNotFound {
			t.Fatalf("PatchProject чужой: %v", err)
		}
		if err := r.DeleteProject(ctx, u2, p1.ID); err != model.ErrProjectNotFound {
			t.Fatalf("DeleteProject чужой: %v", err)
		}
		if err := r.ReorderTasks(ctx, u2, TaskFilter{}, []int{mine.ID, theirs.ID}); err != nil {
			t.Fatal(err)
		}
		if err := r.ReorderProjects(ctx, u2, []int{p1.ID}); err != nil {
			t.Fatal(err)
		}
		tomorrow := d0.AddDays(1)
		if err := r.PlanDay(ctx, u2, tomorrow, []int{mine.ID}, []int{sub.ID}); err != nil {
			t.Fatal(err)
		}
		got, err := r.GetTask(ctx, u1, mine.ID)
		if err != nil || got.Title != "моя" || got.Position != mine.Position || !eqPtr(got.ScheduledFor, d0) {
			t.Fatalf("задачу u1 задело действиями u2: %+v (%v)", got, err)
		}
		if p, _ := r.GetProject(ctx, u1, p1.ID); p.Name != "мой" || p.Position != p1.Position {
			t.Fatalf("список u1 задело: %+v", p)
		}
		if act, _ := r.DoneActivity(ctx, u2, DateRange{From: d0, To: d0}, time.UTC); len(act) != 0 {
			t.Fatalf("активность u2: %v", act)
		}

		// связать свою задачу с чужим списком или чужим родителем нельзя (в базе — внешние ключи)
		if _, err := r.CreateTask(ctx, u2, NewTask{Title: "в чужой список", Priority: "low", ProjectID: &p1.ID}); err == nil {
			t.Fatal("задача u2 создана в списке u1")
		}
		if _, err := r.CreateTask(ctx, u2, NewTask{Title: "чужая подзадача", Priority: "low", ParentID: &mine.ID}); err == nil {
			t.Fatal("подзадача u2 создана у задачи u1")
		}
		if _, err := r.PatchTask(ctx, u2, theirs.ID, TaskPatch{ProjectID: model.Opt[int]{Set: true, Value: &p1.ID}}); err == nil {
			t.Fatal("задача u2 перенесена в список u1")
		}
		// удаление своего списка не трогает чужие задачи
		if err := r.DeleteProject(ctx, u1, p1.ID); err != nil {
			t.Fatal(err)
		}
		if got, _ := r.GetTask(ctx, u2, theirs.ID); got.ID != theirs.ID {
			t.Fatal("задача u2 пропала")
		}
	})

	t.Run("users and sessions", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		u, err := r.CreateUser(ctx, "alice", "hash")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.CreateUser(ctx, "alice", "x"); err != model.ErrLoginTaken {
			t.Fatalf("повторный логин: %v", err)
		}
		if got, err := r.UserByLogin(ctx, "alice"); err != nil || got.ID != u.ID || got.PasswordHash != "hash" {
			t.Fatalf("UserByLogin: %+v %v", got, err)
		}
		if _, err := r.UserByLogin(ctx, "nobody"); err != model.ErrUserNotFound {
			t.Fatalf("нет логина: %v", err)
		}
		if err := r.SetPassword(ctx, u.ID, "new"); err != nil {
			t.Fatal(err)
		}
		if got, _ := r.UserByLogin(ctx, "alice"); got.PasswordHash != "new" {
			t.Fatalf("пароль не сменился: %q", got.PasswordHash)
		}
		if users, _ := r.ListUsers(ctx); !slices.ContainsFunc(users, func(x model.User) bool { return x.Login == "alice" }) {
			t.Fatalf("ListUsers: %+v", users)
		}

		// от настоящих часов: CreateSession чистит истёкшие по времени базы
		now := time.Now().UTC().Truncate(time.Second)
		h1, h2, old := []byte("hash-one-32-bytes-long-.........."), []byte("hash-two"), []byte("old")
		if err := r.CreateSession(ctx, u.ID, old, now.Add(-time.Hour)); err != nil { // уже истёкшая
			t.Fatal(err)
		}
		if err := r.CreateSession(ctx, u.ID, h1, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := r.CreateSession(ctx, u.ID, h2, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		got, exp, err := r.SessionUser(ctx, h1, now)
		if err != nil || got.ID != u.ID || !exp.Equal(now.Add(time.Hour)) {
			t.Fatalf("SessionUser: %+v %v %v", got, exp, err)
		}
		if _, _, err := r.SessionUser(ctx, old, now); err != model.ErrUnauthorized {
			t.Fatalf("истёкшая сессия: %v", err)
		}
		if _, _, err := r.SessionUser(ctx, h1, now.Add(2*time.Hour)); err != model.ErrUnauthorized {
			t.Fatalf("сессия после срока: %v", err)
		}
		if err := r.ExtendSession(ctx, h1, now.Add(48*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, exp, _ := r.SessionUser(ctx, h1, now.Add(2*time.Hour)); !exp.Equal(now.Add(48 * time.Hour)) {
			t.Fatalf("продление: %v", exp)
		}
		if err := r.DeleteSession(ctx, h1); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.SessionUser(ctx, h1, now); err != model.ErrUnauthorized {
			t.Fatalf("после выхода: %v", err)
		}
		if _, _, err := r.SessionUser(ctx, h2, now); err != nil {
			t.Fatalf("другая сессия закрылась: %v", err)
		}
		if err := r.DeleteUserSessions(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.SessionUser(ctx, h2, now); err != model.ErrUnauthorized {
			t.Fatalf("после выхода везде: %v", err)
		}
	})

	t.Run("filters and sort", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		p, err := r.CreateProject(ctx, u1, "go", "#6AA6FF")
		if err != nil {
			t.Fatal(err)
		}

		today := mustCreate(t, r, NewTask{Title: "today", ScheduledFor: &d0, ProjectID: &p.ID, Priority: "high"})
		overdue := mustCreate(t, r, NewTask{Title: "overdue", DueDate: ptr(d0.AddDays(-2))})
		carry := mustCreate(t, r, NewTask{Title: "carry", ScheduledFor: ptr(d0.AddDays(-1)), Priority: "medium"})
		soon := mustCreate(t, r, NewTask{Title: "soon", DueDate: ptr(d0.AddDays(7)), ProjectID: &p.ID})
		later := mustCreate(t, r, NewTask{Title: "later", DueDate: ptr(d0.AddDays(8))})
		plain := mustCreate(t, r, NewTask{Title: "plain"})
		sub := mustCreate(t, r, NewTask{Title: "sub", ParentID: &plain.ID, ScheduledFor: &d0})
		done := mustCreate(t, r, NewTask{Title: "done", ScheduledFor: &d0})
		if _, err := r.PatchTask(ctx, u1, done.ID, TaskPatch{Done: ptr(true)}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.PatchTask(ctx, u1, sub.ID, TaskPatch{Done: ptr(true)}); err != nil {
			t.Fatal(err)
		}

		f := false
		future := time.Now().Add(time.Hour)
		cases := []struct {
			name string
			q    TaskQuery
			want []int
		}{
			{"all roots", TaskQuery{}, []int{today.ID, overdue.ID, carry.ID, soon.ID, later.ID, plain.ID, done.ID}},
			{"not done", TaskQuery{Filter: TaskFilter{Done: &f}}, []int{today.ID, overdue.ID, carry.ID, soon.ID, later.ID, plain.ID}},
			{"scheduled on", TaskQuery{Filter: TaskFilter{Done: &f, ScheduledOn: &d0}}, []int{today.ID}},
			{"not scheduled on", TaskQuery{Filter: TaskFilter{Done: &f, NotScheduledOn: &d0}}, []int{overdue.ID, carry.ID, soon.ID, later.ID, plain.ID}},
			{"scheduled before", TaskQuery{Filter: TaskFilter{ScheduledBefore: &d0}}, []int{carry.ID}},
			{"due before", TaskQuery{Filter: TaskFilter{DueBefore: &d0}}, []int{overdue.ID}},
			{"due between", TaskQuery{Filter: TaskFilter{DueBetween: &DateRange{d0, d0.AddDays(7)}}}, []int{soon.ID}},
			{"week", TaskQuery{Filter: TaskFilter{Done: &f, AnyDateBetween: &DateRange{d0, d0.AddDays(7)}}}, []int{today.ID, soon.ID}},
			{"project", TaskQuery{Filter: TaskFilter{ProjectID: &p.ID}}, []int{today.ID, soon.ID}},
			{"inbox", TaskQuery{Filter: TaskFilter{Done: &f, Inbox: true}}, []int{overdue.ID, carry.ID, later.ID, plain.ID}},
			{"no dates", TaskQuery{Filter: TaskFilter{NoDates: true}}, []int{plain.ID}},
			{"updated before future", TaskQuery{Filter: TaskFilter{NoDates: true, UpdatedBefore: &future}}, []int{plain.ID}},
			{"updated before d0", TaskQuery{Filter: TaskFilter{UpdatedBefore: ptr(d0.Time(time.UTC))}}, []int{}},
			{"done between", TaskQuery{Filter: TaskFilter{DoneBetween: &TimeRange{time.Now().Add(-time.Hour), future}}}, []int{done.ID}},
			{"created between", TaskQuery{Filter: TaskFilter{CreatedBetween: &TimeRange{time.Now().Add(-time.Hour), future}, Inbox: true, NoDates: true}}, []int{plain.ID}},
			{"sort due_date asc, nulls last", TaskQuery{Filter: TaskFilter{Done: &f}, Sort: SortDueDate}, []int{overdue.ID, soon.ID, later.ID, today.ID, carry.ID, plain.ID}},
			{"sort due_date desc, nulls last", TaskQuery{Filter: TaskFilter{Done: &f}, Sort: SortDueDate, Desc: true}, []int{later.ID, soon.ID, overdue.ID, today.ID, carry.ID, plain.ID}},
			{"sort priority", TaskQuery{Filter: TaskFilter{Done: &f}, Sort: SortPriority}, []int{today.ID, carry.ID, overdue.ID, soon.ID, later.ID, plain.ID}},
			{"position desc", TaskQuery{Filter: TaskFilter{Inbox: true, Done: &f}, Desc: true}, []int{plain.ID, later.ID, carry.ID, overdue.ID}},
			{"page", TaskQuery{Filter: TaskFilter{Done: &f}, Limit: 2, Offset: 1}, []int{overdue.ID, carry.ID}},
			{"page past end", TaskQuery{Filter: TaskFilter{Done: &f}, Limit: 2, Offset: 50}, []int{}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				items, total, err := r.ListTasks(ctx, u1, tc.q)
				if err != nil {
					t.Fatal(err)
				}
				if got := ids(items); !slices.Equal(got, tc.want) {
					t.Fatalf("ids = %v, want %v", got, tc.want)
				}
				if tc.q.Limit == 0 && total != len(tc.want) {
					t.Fatalf("total = %d, want %d", total, len(tc.want))
				}
			})
		}

		_, total, err := r.ListTasks(ctx, u1, TaskQuery{Filter: TaskFilter{Done: &f}, Limit: 2})
		if err != nil || total != 6 {
			t.Fatalf("total до пагинации = %d, %v; want 6", total, err)
		}

		// прогресс подзадач у корня
		items, _, err := r.ListTasks(ctx, u1, TaskQuery{Filter: TaskFilter{NoDates: true}})
		if err != nil {
			t.Fatal(err)
		}
		if s := items[0].SubtaskStats; s == nil || *s != (model.Stats{Done: 1, Total: 1}) {
			t.Fatalf("subtask_stats = %+v, want {1 1}", s)
		}

		projects, err := r.ListProjects(ctx, u1, false, d0)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(projects, func(x model.Project) bool { return x.ID == p.ID })
		if i < 0 || *projects[i].Counts != (model.ProjectCounts{Active: 2, Overdue: 0}) {
			t.Fatalf("counts = %+v", projects)
		}
		projects, _ = r.ListProjects(ctx, u1, false, d0.AddDays(8))
		i = slices.IndexFunc(projects, func(x model.Project) bool { return x.ID == p.ID })
		if projects[i].Counts.Overdue != 1 {
			t.Fatalf("overdue на d0+8 = %d, want 1", projects[i].Counts.Overdue)
		}
	})

	t.Run("patch three states", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		task := mustCreate(t, r, NewTask{Title: "x", DueDate: &d0, ScheduledFor: &d0})
		created := task.UpdatedAt

		// ключ отсутствует — поле не трогаем; null — очищаем
		got, err := r.PatchTask(ctx, u1, task.ID, TaskPatch{
			DueDate: model.Opt[model.Date]{Set: true},
			Note:    model.Opt[string]{Set: true, Value: ptr("заметка")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.DueDate != nil {
			t.Fatalf("due_date = %v, want null", got.DueDate)
		}
		if got.ScheduledFor == nil || *got.ScheduledFor != d0 {
			t.Fatalf("scheduled_for = %v, want не тронут", got.ScheduledFor)
		}
		if got.Note == nil || *got.Note != "заметка" {
			t.Fatalf("note = %v", got.Note)
		}
		if got.UpdatedAt.Before(created) {
			t.Fatal("updated_at не обновился")
		}

		got, err = r.PatchTask(ctx, u1, task.ID, TaskPatch{Done: ptr(true)})
		if err != nil || !got.Done || got.DoneAt == nil {
			t.Fatalf("done: %+v, %v", got, err)
		}
		got, err = r.PatchTask(ctx, u1, task.ID, TaskPatch{Done: ptr(false)})
		if err != nil || got.Done || got.DoneAt != nil {
			t.Fatalf("undone: %+v, %v", got, err)
		}
		if got.Note == nil {
			t.Fatal("note стёрся PATCH-ем без этого ключа")
		}

		// null в полях-указателях (не датах) тоже доходит до базы как NULL
		p, _ := r.CreateProject(ctx, u1, "p", "#000000")
		if _, err := r.PatchTask(ctx, u1, task.ID, TaskPatch{ProjectID: model.Opt[int]{Set: true, Value: &p.ID}}); err != nil {
			t.Fatal(err)
		}
		got, err = r.PatchTask(ctx, u1, task.ID, TaskPatch{
			ProjectID: model.Opt[int]{Set: true},
			Note:      model.Opt[string]{Set: true},
		})
		if err != nil || got.ProjectID != nil || got.Note != nil {
			t.Fatalf("null project_id/note: %+v, %v", got, err)
		}

		if _, err := r.PatchTask(ctx, u1, 9999, TaskPatch{Title: ptr("y")}); err != model.ErrNotFound {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("postponed counter", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		task := mustCreate(t, r, NewTask{Title: "x"})
		date := func(d model.Date) model.Opt[model.Date] { return model.Opt[model.Date]{Set: true, Value: &d} }
		clear := model.Opt[model.Date]{Set: true}

		steps := []struct {
			name  string
			patch TaskPatch
			want  int
		}{
			{"первая дата — не перенос", TaskPatch{DueDate: date(d0), ScheduledFor: date(d0)}, 0},
			{"раньше — не перенос", TaskPatch{ScheduledFor: date(d0.AddDays(-1))}, 0},
			{"та же дата", TaskPatch{DueDate: date(d0)}, 0},
			{"позже", TaskPatch{ScheduledFor: date(d0.AddDays(2))}, 1},
			{"обе позже — один перенос", TaskPatch{DueDate: date(d0.AddDays(5)), ScheduledFor: date(d0.AddDays(5))}, 2},
			{"снятие — не перенос", TaskPatch{DueDate: clear, ScheduledFor: clear}, 2},
			{"без дат в патче", TaskPatch{Title: ptr("y")}, 2},
		}
		for _, s := range steps {
			got, err := r.PatchTask(ctx, u1, task.ID, s.patch)
			if err != nil {
				t.Fatal(err)
			}
			if got.Postponed != s.want {
				t.Fatalf("%s: postponed = %d, want %d", s.name, got.Postponed, s.want)
			}
		}

		// сборка дня: перенос, только если день уже стоял раньше
		if _, err := r.PatchTask(ctx, u1, task.ID, TaskPatch{ScheduledFor: date(d0)}); err != nil {
			t.Fatal(err)
		}
		if err := r.PlanDay(ctx, u1, d0.AddDays(1), []int{task.ID}, nil); err != nil {
			t.Fatal(err)
		}
		if err := r.PlanDay(ctx, u1, d0.AddDays(1), []int{task.ID}, nil); err != nil {
			t.Fatal(err)
		}
		if got, _ := r.GetTask(ctx, u1, task.ID); got.Postponed != 3 {
			t.Fatalf("после PlanDay postponed = %d, want 3", got.Postponed)
		}
	})

	t.Run("stats tasks", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		other, err := r.CreateUser(ctx, "other", "")
		if err != nil {
			t.Fatal(err)
		}
		active := mustCreate(t, r, NewTask{Title: "active"})
		done := mustCreate(t, r, NewTask{Title: "done"})
		mustCreate(t, r, NewTask{Title: "sub", ParentID: &active.ID})
		if _, err := r.PatchTask(ctx, u1, done.ID, TaskPatch{Done: ptr(true)}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.CreateTask(ctx, other.ID, NewTask{Title: "чужая", Priority: "low"}); err != nil {
			t.Fatal(err)
		}

		// время берём с запасом: у Postgres и у теста разные часы
		got, err := r.StatsTasks(ctx, u1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(got), []int{active.ID, done.ID}) {
			t.Fatalf("since час назад: %v, want [%d %d]", ids(got), active.ID, done.ID)
		}
		if got[1].DoneAt == nil || got[1].CreatedAt.IsZero() {
			t.Fatalf("нет дат у выполненной: %+v", got[1])
		}
		// выполненная раньше since отсекается, невыполненная остаётся всегда
		got, err = r.StatsTasks(ctx, u1, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(got), []int{active.ID}) {
			t.Fatalf("since через час: %v, want [%d]", ids(got), active.ID)
		}
	})

	t.Run("search", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		a := mustCreate(t, r, NewTask{Title: "Докер для todo"})
		b := mustCreate(t, r, NewTask{Title: "курсовая", Note: ptr("глава про ДОКЕР-сети")})
		c := mustCreate(t, r, NewTask{Title: "скидка 50% на курс"})
		d := mustCreate(t, r, NewTask{Title: "snake_case в go"})
		mustCreate(t, r, NewTask{Title: "докер внутри подзадачи", ParentID: &b.ID})
		done := mustCreate(t, r, NewTask{Title: "докер-компоуз"})
		if _, err := r.PatchTask(ctx, u1, done.ID, TaskPatch{Done: ptr(true)}); err != nil {
			t.Fatal(err)
		}
		notDone, yes := false, true

		find := func(q string, doneFilter *bool) []int {
			t.Helper()
			items, total, err := r.ListTasks(ctx, u1, TaskQuery{Filter: TaskFilter{Search: q, Done: doneFilter}})
			if err != nil {
				t.Fatal(err)
			}
			if total != len(items) {
				t.Fatalf("total %d != %d", total, len(items))
			}
			return ids(items)
		}
		check := func(name string, got, want []int) {
			t.Helper()
			if !slices.Equal(got, want) {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
		// регистр кириллицы, заметка; подзадачи не ищутся (только корневые, как во всех выдачах)
		check("докер активные", find("докер", &notDone), []int{a.ID, b.ID})
		check("ДОКЕР выполненные", find("ДОКЕР", &yes), []int{done.ID})
		check("% буквально", find("50%", nil), []int{c.ID})
		check("% не шаблон", find("%", nil), []int{c.ID})
		check("_ буквально", find("_", nil), []int{d.ID})
		check("нет совпадений", find("kubernetes", nil), []int{})
	})

	t.Run("repeat and note on create", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		task := mustCreate(t, r, NewTask{Title: "зарядка", ScheduledFor: &d0, Note: ptr("10 мин"), Repeat: ptr("daily")})
		if task.Repeat == nil || *task.Repeat != "daily" || task.Note == nil || *task.Note != "10 мин" {
			t.Fatalf("create: repeat %v note %v", task.Repeat, task.Note)
		}
		got, err := r.PatchTask(ctx, u1, task.ID, TaskPatch{Repeat: model.Opt[string]{Set: true, Value: ptr("weekly:1,4")}})
		if err != nil || got.Repeat == nil || *got.Repeat != "weekly:1,4" {
			t.Fatalf("patch repeat: %v, %v", got.Repeat, err)
		}
		got, err = r.PatchTask(ctx, u1, task.ID, TaskPatch{Repeat: model.Opt[string]{Set: true}})
		if err != nil || got.Repeat != nil {
			t.Fatalf("null repeat: %v, %v", got.Repeat, err)
		}
		plain := mustCreate(t, r, NewTask{Title: "обычная"})
		if plain.Repeat != nil || plain.Note != nil {
			t.Fatalf("без repeat/note: %v %v", plain.Repeat, plain.Note)
		}
	})

	t.Run("subtasks follow parent", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		p, _ := r.CreateProject(ctx, u1, "a", "#000000")
		parent := mustCreate(t, r, NewTask{Title: "parent"})
		s1 := mustCreate(t, r, NewTask{Title: "s1", ParentID: &parent.ID})
		s2 := mustCreate(t, r, NewTask{Title: "s2", ParentID: &parent.ID})

		if _, err := r.PatchTask(ctx, u1, parent.ID, TaskPatch{ProjectID: model.Opt[int]{Set: true, Value: &p.ID}}); err != nil {
			t.Fatal(err)
		}
		subs, err := r.Subtasks(ctx, u1, parent.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(subs), []int{s1.ID, s2.ID}) {
			t.Fatalf("subtasks = %v", ids(subs))
		}
		for _, s := range subs {
			if s.ProjectID == nil || *s.ProjectID != p.ID {
				t.Fatalf("подзадача %d не переехала: %v", s.ID, s.ProjectID)
			}
		}

		// удаление списка — задачи во «Входящие»
		if err := r.DeleteProject(ctx, u1, p.ID); err != nil {
			t.Fatal(err)
		}
		got, _ := r.GetTask(ctx, u1, parent.ID)
		if got.ProjectID != nil {
			t.Fatalf("project_id после удаления списка = %v", *got.ProjectID)
		}
		if err := r.DeleteProject(ctx, u1, p.ID); err != model.ErrProjectNotFound {
			t.Fatalf("повторное удаление: %v", err)
		}

		// удаление родителя — каскадом подзадачи
		if err := r.DeleteTask(ctx, u1, parent.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.GetTask(ctx, u1, s1.ID); err != model.ErrNotFound {
			t.Fatalf("подзадача пережила родителя: %v", err)
		}
		if err := r.DeleteTask(ctx, u1, parent.ID); err != model.ErrNotFound {
			t.Fatalf("повторное удаление: %v", err)
		}
	})

	t.Run("reorder and plan", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		p, _ := r.CreateProject(ctx, u1, "a", "#000000")
		a := mustCreate(t, r, NewTask{Title: "a", ProjectID: &p.ID})
		b := mustCreate(t, r, NewTask{Title: "b", ProjectID: &p.ID})
		c := mustCreate(t, r, NewTask{Title: "c", ProjectID: &p.ID})
		inbox := mustCreate(t, r, NewTask{Title: "inbox"})

		// inbox не из scope — игнорируется
		if err := r.ReorderTasks(ctx, u1, TaskFilter{ProjectID: &p.ID}, []int{c.ID, inbox.ID, a.ID, b.ID}); err != nil {
			t.Fatal(err)
		}
		items, _, _ := r.ListTasks(ctx, u1, TaskQuery{Filter: TaskFilter{ProjectID: &p.ID}})
		if !slices.Equal(ids(items), []int{c.ID, a.ID, b.ID}) {
			t.Fatalf("order = %v", ids(items))
		}
		got, _ := r.GetTask(ctx, u1, inbox.ID)
		if got.Position != inbox.Position {
			t.Fatalf("position задачи вне scope изменилась: %d → %d", inbox.Position, got.Position)
		}

		if err := r.PlanDay(ctx, u1, d0, []int{a.ID, b.ID}, nil); err != nil {
			t.Fatal(err)
		}
		// c не запланирована на d0 — remove её не трогает
		if _, err := r.PatchTask(ctx, u1, c.ID, TaskPatch{ScheduledFor: model.Opt[model.Date]{Set: true, Value: ptr(d0.AddDays(1))}}); err != nil {
			t.Fatal(err)
		}
		if err := r.PlanDay(ctx, u1, d0, nil, []int{a.ID, c.ID}); err != nil {
			t.Fatal(err)
		}
		items, _, _ = r.ListTasks(ctx, u1, TaskQuery{Filter: TaskFilter{ScheduledOn: &d0}})
		if !slices.Equal(ids(items), []int{b.ID}) {
			t.Fatalf("planned = %v, want [%d]", ids(items), b.ID)
		}
		got, _ = r.GetTask(ctx, u1, c.ID)
		if got.ScheduledFor == nil {
			t.Fatal("remove снял день у задачи, запланированной на другой день")
		}
	})

	t.Run("projects", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		a, _ := r.CreateProject(ctx, u1, "a", "#111111")
		b, _ := r.CreateProject(ctx, u1, "b", "#222222")
		if b.Position <= a.Position {
			t.Fatalf("новый список не в конце: %d <= %d", b.Position, a.Position)
		}
		if err := r.ReorderProjects(ctx, u1, []int{b.ID, a.ID}); err != nil {
			t.Fatal(err)
		}
		got, err := r.PatchProject(ctx, u1, a.ID, ProjectPatch{Archived: ptr(true), Name: ptr("aa")})
		if err != nil || !got.Archived || got.Name != "aa" || got.Color != "#111111" {
			t.Fatalf("patch: %+v, %v", got, err)
		}
		active, _ := r.ListProjects(ctx, u1, false, d0)
		all, _ := r.ListProjects(ctx, u1, true, d0)
		if len(all) != len(active)+1 {
			t.Fatalf("archived: active %d, all %d", len(active), len(all))
		}
		if slices.ContainsFunc(active, func(p model.Project) bool { return p.ID == a.ID }) {
			t.Fatal("архивный список в выдаче по умолчанию")
		}
		if _, err := r.PatchProject(ctx, u1, 9999, ProjectPatch{Name: ptr("x")}); err != model.ErrProjectNotFound {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestPostgres_DoneActivityUsesAppTZ(t *testing.T) {
	db := openTestSchema(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := NewPostgresRepo(db)
	ctx := context.Background()
	for range 3 {
		mustCreate(t, r, NewTask{Title: "x"})
	}
	// 20.09 22:30 UTC — это уже 21.09 по Москве; 21.09 20:59 UTC — ещё 21.09; 21.09 21:00 UTC — 22.09
	mustExec(t, db, `UPDATE tasks SET done = true, done_at = CASE id
		WHEN 1 THEN '2026-09-20 22:30:00Z'::timestamptz
		WHEN 2 THEN '2026-09-21 20:59:00Z'::timestamptz
		ELSE '2026-09-21 21:00:00Z'::timestamptz END`)

	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.DoneActivity(ctx, u1, DateRange{From: d0, To: d0}, msk)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.DayCount{{Date: d0, Done: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("activity = %+v, want %+v", got, want)
	}

	// фейк считает так же
	fr := &FakeRepo{}
	for _, at := range []string{"2026-09-20T22:30:00Z", "2026-09-21T20:59:00Z", "2026-09-21T21:00:00Z"} {
		ts, _ := time.Parse(time.RFC3339, at)
		fr.Tasks = append(fr.Tasks, model.Task{ID: len(fr.Tasks) + 1, UserID: u1, Done: true, DoneAt: &ts})
	}
	got, _ = fr.DoneActivity(ctx, u1, DateRange{From: d0, To: d0}, msk)
	if !slices.Equal(got, want) {
		t.Fatalf("fake activity = %+v, want %+v", got, want)
	}
}
