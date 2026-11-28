package model

import (
	"errors"
	"time"
)

var (
	ErrInvalidFixedEvent     = errors.New("invalid fixed event")
	ErrFixedEventNotFound    = errors.New("fixed event not found")
	ErrFixedEventConflict    = errors.New("fixed event revision is stale")
	ErrFixedEventKeyConflict = errors.New("idempotency key already used for a different event")
)

type FixedEventInput struct {
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type FixedEvent struct {
	ID       int64 `json:"id,string"`
	Revision int64 `json:"revision,string"`
	FixedEventInput
}

type FixedEventPatch struct {
	Revision int64
	Title    *string
	Start    *time.Time
	End      *time.Time
}

type ScheduleTask struct {
	TaskID    int  `json:"task_id"`
	Pinned    bool `json:"pinned"`
	Estimated bool `json:"estimated"`
	Done      bool `json:"done"`
}

type ScheduleBlock struct {
	Kind     string    `json:"kind"`
	ID       string    `json:"id"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Title    string    `json:"title,omitempty"`
	Revision string    `json:"revision,omitempty"`
	*ScheduleTask
}

type Schedule struct {
	Date            Date            `json:"date"`
	Zone            string          `json:"zone"`
	Revision        string          `json:"revision"`
	Blocks          []ScheduleBlock `json:"blocks"`
	UntimedTaskIDs  []int           `json:"untimed_task_ids"`
	TaskMinutes     int             `json:"task_minutes"`
	CapacityMinutes int             `json:"capacity_minutes"`
	Warnings        []string        `json:"warnings"`
}
