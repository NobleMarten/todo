package model

import "errors"

var (
	ErrInvalidPlanningSettings  = errors.New("invalid planning settings")
	ErrPlanningSettingsConflict = errors.New("planning settings revision is stale")
)

type AvailabilityWindow struct {
	Weekday int    `json:"weekday"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type PlanningPreferences struct {
	Zone           string               `json:"zone"`
	Windows        []AvailabilityWindow `json:"windows"`
	DefaultMinutes int                  `json:"default_minutes"`
	MaxTaskMinutes int                  `json:"max_task_minutes"`
	BreakMinutes   int                  `json:"break_minutes"`
	ReserveMinutes int                  `json:"reserve_minutes"`
}

type PlanningSettings struct {
	Revision string `json:"revision"`
	PlanningPreferences
}

type PlanningSettingsPatch struct {
	Revision       string                    `json:"revision"`
	Zone           Opt[string]               `json:"zone"`
	Windows        Opt[[]AvailabilityWindow] `json:"windows"`
	DefaultMinutes Opt[int]                  `json:"default_minutes"`
	MaxTaskMinutes Opt[int]                  `json:"max_task_minutes"`
	BreakMinutes   Opt[int]                  `json:"break_minutes"`
	ReserveMinutes Opt[int]                  `json:"reserve_minutes"`
}
