package model

import "time"

type TaskTiming struct {
	StartsAt            *time.Time `json:"starts_at"`
	DurationMinutes     *int       `json:"duration_minutes"`
	Pinned              bool       `json:"pinned"`
	ExcludeFromAutoPlan bool       `json:"exclude_from_auto_plan"`
}

type Task struct {
	TaskTiming
	Revision     int64      `json:"revision,string"`
	ID           int        `json:"id"`
	UserID       int        `json:"-"` // владелец; наружу не отдаётся — чужих задач клиент не видит
	Title        string     `json:"title"`
	Done         bool       `json:"done"`
	Priority     string     `json:"priority"` // high | medium | low
	ProjectID    *int       `json:"project_id"`
	ParentID     *int       `json:"parent_id"`
	DueDate      *Date      `json:"due_date"`      // дедлайн: позже нельзя
	ScheduledFor *Date      `json:"scheduled_for"` // день, когда садишься за задачу
	Position     int        `json:"position"`
	Note         *string    `json:"note"`
	Repeat       *string    `json:"repeat"` // правило повтора (model.Repeat), nil — не повторяется
	CreatedAt    time.Time  `json:"created_at"`
	DoneAt       *time.Time `json:"done_at"`
	UpdatedAt    time.Time  `json:"updated_at"`              // последняя правка через PATCH; reorder не считается
	Postponed    int        `json:"postponed"`               // сколько раз due_date/scheduled_for сдвигали позже
	Subtasks     []Task     `json:"subtasks,omitempty"`      // только в GET /tasks/{id}
	SubtaskStats *Stats     `json:"subtask_stats,omitempty"` // только у корневых задач в списках
}

// Stats — прогресс подзадач: сколько выполнено из скольких.
type Stats struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// DayCount — сколько задач выполнено за календарный день (грид активности).
type DayCount struct {
	Date Date `json:"date"`
	Done int  `json:"done"`
}
