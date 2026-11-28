package model

import (
	"errors"
	"time"
)

var (
	ErrPlanPlacementConflict = errors.New("proposed placement overlaps or exceeds availability")
	ErrInvalidPlan           = errors.New("invalid plan request")
	ErrPlanConflict          = errors.New("plan is stale or conflicts with the schedule")
)

type PlanReason struct {
	HadSlot bool   `json:"had_slot,omitempty"`
	Title   string `json:"title,omitempty"`
	TaskID  int    `json:"task_id"`
	Code    string `json:"code"`
}

type PlanPreview struct {
	ID              string          `json:"id"`
	BaseRevision    string          `json:"base_revision"`
	ExpiresAt       time.Time       `json:"expires_at"`
	Blocks          []ScheduleBlock `json:"blocks"`
	Reasons         []PlanReason    `json:"reasons"`
	Unplaced        []PlanReason    `json:"unplaced"`
	TaskMinutes     int             `json:"task_minutes"`
	CapacityMinutes int             `json:"capacity_minutes"`
	Warnings        []string        `json:"warnings"`
}

type PlanEdit struct {
	TaskID int        `json:"task_id"`
	Action string     `json:"action"`
	Start  *time.Time `json:"start,omitempty"`
	Pinned *bool      `json:"pinned,omitempty"`
}

type PlanConfirmation struct {
	PreviewID    string     `json:"preview_id"`
	BaseRevision string     `json:"base_revision"`
	Edits        []PlanEdit `json:"edits"`
}

type PlanPlacement struct {
	DurationMinutes *int
	TaskID          int
	Start           *time.Time
	Pinned          bool
}

type DayReview struct {
	Date          Date  `json:"date"`
	DoneIDs       []int `json:"done_ids"`
	UnfinishedIDs []int `json:"unfinished_ids"`
}
