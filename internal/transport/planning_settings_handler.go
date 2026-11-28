package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"todo/internal/model"
)

type PlanningSettingsService interface {
	Get(context.Context, int) (model.PlanningSettings, error)
	Patch(context.Context, int, model.PlanningSettingsPatch) (model.PlanningSettings, error)
}

func RegisterPlanningSettings(mux *http.ServeMux, service PlanningSettingsService) {
	mux.HandleFunc("GET /day/settings", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		settings, err := service.Get(r.Context(), userID)
		if err != nil {
			WriteError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	}))

	mux.HandleFunc("PATCH /day/settings", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		var patch *model.PlanningSettingsPatch
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&patch); err != nil || patch == nil {
			WriteError(w, fmt.Errorf("%w: expected a settings object", model.ErrInvalidBody))
			return
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			WriteError(w, fmt.Errorf("%w: expected a single JSON object", model.ErrInvalidBody))
			return
		}
		settings, err := service.Patch(r.Context(), userID, *patch)
		if err != nil {
			WriteError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	}))
}
