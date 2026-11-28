package transport

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"todo/internal/model"
	"todo/internal/service"
)

func RegisterSchedule(mux *http.ServeMux, schedule *service.ScheduleService) {
	mux.HandleFunc("GET /day/schedule", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		date, err := queryDate(r.URL.Query(), "date")
		if err == nil && date == nil {
			err = fmt.Errorf("%w: date is required", model.ErrInvalidDate)
		}
		if err != nil {
			WriteError(w, err)
			return
		}
		snapshot, err := schedule.Get(r.Context(), userID, *date)
		if err != nil {
			WriteError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, snapshot)
	}))

	mux.HandleFunc("POST /day/events", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		var req struct {
			Title string `json:"title"`
			Start string `json:"start"`
			End   string `json:"end"`
		}
		if err := decodeJSON(w, r, &req); err != nil {
			WriteError(w, err)
			return
		}
		start, err := eventInstant(req.Start)
		if err != nil {
			WriteError(w, err)
			return
		}
		end, err := eventInstant(req.End)
		if err != nil {
			WriteError(w, err)
			return
		}
		event, err := schedule.CreateEvent(r.Context(), userID, r.Header.Get("Idempotency-Key"),
			model.FixedEventInput{Title: req.Title, Start: start, End: end})
		if err != nil {
			WriteError(w, err)
			return
		}
		writeFixedEvent(w, http.StatusCreated, event)
	}))

	mux.HandleFunc("PATCH /day/events/{id}", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		id, err := fixedEventNumber(r.PathValue("id"))
		if err != nil {
			WriteError(w, err)
			return
		}
		patch, err := readFixedEventPatch(w, r)
		if err != nil {
			WriteError(w, err)
			return
		}
		event, err := schedule.UpdateEvent(r.Context(), userID, id, patch)
		if err != nil {
			WriteError(w, err)
			return
		}
		writeFixedEvent(w, http.StatusOK, event)
	}))

	mux.HandleFunc("DELETE /day/events/{id}", withUser(func(w http.ResponseWriter, r *http.Request, userID int) {
		id, err := fixedEventNumber(r.PathValue("id"))
		if err != nil {
			WriteError(w, err)
			return
		}
		tag := r.Header.Get("If-Match")
		if !strings.HasPrefix(tag, `"`) || !strings.HasSuffix(tag, `"`) || len(tag) < 3 {
			WriteError(w, fmt.Errorf("%w: If-Match must contain the quoted event revision", model.ErrInvalidFixedEvent))
			return
		}
		revision, err := fixedEventNumber(tag[1 : len(tag)-1])
		if err == nil {
			err = schedule.DeleteEvent(r.Context(), userID, id, revision)
		}
		if err != nil {
			WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

func fixedEventNumber(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != raw {
		return 0, fmt.Errorf("%w: expected event ID or revision", model.ErrInvalidFixedEvent)
	}
	return n, nil
}

func eventInstant(raw string) (time.Time, error) {
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil || !rfc3339Instant.MatchString(raw) {
		return time.Time{}, fmt.Errorf("%w: event boundaries must be RFC 3339", model.ErrInvalidFixedEvent)
	}
	return value, nil
}

func readFixedEventPatch(w http.ResponseWriter, r *http.Request) (model.FixedEventPatch, error) {
	var req struct {
		Revision string            `json:"revision"`
		Title    model.Opt[string] `json:"title"`
		Start    model.Opt[string] `json:"start"`
		End      model.Opt[string] `json:"end"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return model.FixedEventPatch{}, err
	}
	revision, err := fixedEventNumber(req.Revision)
	if err != nil {
		return model.FixedEventPatch{}, err
	}
	title, err := notNull(req.Title, "title")
	if err != nil {
		return model.FixedEventPatch{}, err
	}
	patch := model.FixedEventPatch{Revision: revision, Title: title}
	for _, field := range []struct {
		name  string
		input model.Opt[string]
		dest  **time.Time
	}{{"start", req.Start, &patch.Start}, {"end", req.End, &patch.End}} {
		value, err := notNull(field.input, field.name)
		if err != nil {
			return model.FixedEventPatch{}, err
		}
		if value != nil {
			instant, err := eventInstant(*value)
			if err != nil {
				return model.FixedEventPatch{}, err
			}
			*field.dest = &instant
		}
	}
	return patch, nil
}

func writeFixedEvent(w http.ResponseWriter, status int, event model.FixedEvent) {
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(event.Revision, 10)))
	writeJSON(w, status, event)
}
