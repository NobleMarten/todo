package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"todo/internal/model"
)

type PlanningSettingsRepo interface {
	LoadPlanningSettings(context.Context, int) (model.PlanningSettings, bool, error)
	SavePlanningSettings(context.Context, int, model.PlanningSettings) (model.PlanningSettings, error)
}

type PlanningSettingsService struct {
	repo        PlanningSettingsRepo
	defaultZone string
}

func NewPlanningSettingsService(repo PlanningSettingsRepo, loc *time.Location) *PlanningSettingsService {
	return &PlanningSettingsService{repo: repo, defaultZone: loc.String()}
}

func (s *PlanningSettingsService) Get(ctx context.Context, userID int) (model.PlanningSettings, error) {
	settings, found, err := s.repo.LoadPlanningSettings(ctx, userID)
	if err != nil || found {
		return settings, err
	}
	return defaultPlanningSettings(s.defaultZone), nil
}

func defaultPlanningSettings(zone string) model.PlanningSettings {
	return model.PlanningSettings{
		Revision: "0",
		PlanningPreferences: model.PlanningPreferences{
			Zone: zone, Windows: []model.AvailabilityWindow{},
			DefaultMinutes: 30, MaxTaskMinutes: 300, BreakMinutes: 10, ReserveMinutes: 40,
		},
	}
}

func (s *PlanningSettingsService) Patch(ctx context.Context, userID int, patch model.PlanningSettingsPatch) (model.PlanningSettings, error) {
	revision, err := strconv.ParseInt(patch.Revision, 10, 64)
	if err != nil || revision < 0 || strconv.FormatInt(revision, 10) != patch.Revision {
		return model.PlanningSettings{}, invalidPlanningSettings("revision is required and must match the format returned by GET")
	}
	if !patch.Zone.Set && !patch.Windows.Set && !patch.DefaultMinutes.Set &&
		!patch.MaxTaskMinutes.Set && !patch.BreakMinutes.Set && !patch.ReserveMinutes.Set {
		return model.PlanningSettings{}, model.ErrNothingToUpdate
	}

	settings, err := s.Get(ctx, userID)
	if err != nil {
		return model.PlanningSettings{}, err
	}
	if patch.Revision != settings.Revision {
		return model.PlanningSettings{}, model.ErrPlanningSettingsConflict
	}
	if err := applyPlanningPatch(&settings.PlanningPreferences, patch); err != nil {
		return model.PlanningSettings{}, err
	}
	return s.repo.SavePlanningSettings(ctx, userID, settings)
}

func applyPlanningPatch(settings *model.PlanningPreferences, patch model.PlanningSettingsPatch) error {
	if patch.Zone.Set {
		if patch.Zone.Value == nil {
			return invalidPlanningSettings("zone cannot be null")
		}
		zone := strings.TrimSpace(*patch.Zone.Value)
		if zone == "" || zone == "Local" {
			return invalidPlanningSettings("zone must be an IANA time zone")
		}
		if _, err := time.LoadLocation(zone); err != nil {
			return invalidPlanningSettings("zone must be an IANA time zone")
		}
		settings.Zone = zone
	}

	if patch.Windows.Set {
		if patch.Windows.Value == nil {
			return invalidPlanningSettings("windows cannot be null; use [] to clear")
		}
		windows := slices.Clone(*patch.Windows.Value)
		slices.SortFunc(windows, func(a, b model.AvailabilityWindow) int {
			if a.Weekday != b.Weekday {
				if a.Weekday < b.Weekday {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Start, b.Start)
		})
		for i, window := range windows {
			if window.Weekday < 1 || window.Weekday > 7 ||
				!validClock(window.Start) || !validClock(window.End) || window.Start >= window.End {
				return invalidPlanningSettings("windows require ISO weekday 1–7 and start < end in HH:mm")
			}
			if i > 0 && windows[i-1].Weekday == window.Weekday && windows[i-1].End > window.Start {
				return invalidPlanningSettings("windows on the same weekday must not overlap")
			}
		}
		settings.Windows = windows
	}

	for _, field := range []struct {
		name  string
		patch model.Opt[int]
		dest  *int
		min   int
	}{
		{"default_minutes", patch.DefaultMinutes, &settings.DefaultMinutes, 1},
		{"max_task_minutes", patch.MaxTaskMinutes, &settings.MaxTaskMinutes, 0},
		{"break_minutes", patch.BreakMinutes, &settings.BreakMinutes, 0},
		{"reserve_minutes", patch.ReserveMinutes, &settings.ReserveMinutes, 0},
	} {
		if !field.patch.Set {
			continue
		}
		if field.patch.Value == nil || *field.patch.Value < field.min || *field.patch.Value > 1440 {
			return invalidPlanningSettings(fmt.Sprintf("%s must be between %d and 1440", field.name, field.min))
		}
		*field.dest = *field.patch.Value
	}
	return nil
}

func validClock(clock string) bool {
	t, err := time.Parse("15:04", clock)
	return err == nil && t.Format("15:04") == clock
}

func invalidPlanningSettings(message string) error {
	return fmt.Errorf("%w: %s", model.ErrInvalidPlanningSettings, message)
}
