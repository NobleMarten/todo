package transport

import (
	"fmt"
	"net/http"
	"todo/internal/model"
	"todo/internal/service"
)

func RegisterPlanner(mux *http.ServeMux, planner *service.Planner) {
	mux.HandleFunc("POST /day/schedule/preview", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		var request struct {
			Date model.Date `json:"date"`
			Mode string     `json:"mode"`
		}
		if err := decodeJSON(w, r, &request); err != nil {
			WriteError(w, err)
			return
		}
		if request.Date.IsZero() {
			WriteError(w, fmt.Errorf("%w: date is required", model.ErrInvalidPlan))
			return
		}
		preview, err := planner.Preview(r.Context(), userID, request.Date, request.Mode)
		if err != nil {
			WriteError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, preview)
	}))

	mux.HandleFunc("POST /day/schedule/confirm", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		var request model.PlanConfirmation
		if err := decodeJSON(w, r, &request); err != nil {
			WriteError(w, err)
			return
		}
		schedule, err := planner.Confirm(r.Context(), userID, r.Header.Get("Idempotency-Key"), request)
		if err != nil {
			WriteError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, schedule)
	}))

	mux.HandleFunc("GET /day/review", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		date, err := queryDate(r.URL.Query(), "date")
		if err == nil && date == nil {
			err = fmt.Errorf("%w: date is required", model.ErrInvalidDate)
		}
		if err != nil {
			WriteError(w, err)
			return
		}
		review, err := planner.Review(r.Context(), userID, *date)
		if err != nil {
			WriteError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, review)
	}))
}
