package transport

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"
	"todo/internal/model"
	"todo/internal/service"
	"todo/internal/storage"
)

type CreateTaskRequest struct {
	StartsAt            *string         `json:"starts_at"`
	DurationMinutes     *int            `json:"duration_minutes"`
	Pinned              model.Opt[bool] `json:"pinned"`
	ExcludeFromAutoPlan model.Opt[bool] `json:"exclude_from_auto_plan"`
	Title               string          `json:"title"`
	Priority            string          `json:"priority"`
	ProjectID           *int            `json:"project_id"`
	ParentID            *int            `json:"parent_id"`
	DueDate             *model.Date     `json:"due_date"`
	ScheduledFor        *model.Date     `json:"scheduled_for"`
	Repeat              *string         `json:"repeat"`
}

// PatchTaskRequest: отсутствующий ключ — не трогать, null — очистить (см. model.Opt).
type PatchTaskRequest struct {
	Revision            model.Opt[string]     `json:"revision"`
	StartsAt            model.Opt[string]     `json:"starts_at"`
	DurationMinutes     model.Opt[int]        `json:"duration_minutes"`
	Pinned              model.Opt[bool]       `json:"pinned"`
	ExcludeFromAutoPlan model.Opt[bool]       `json:"exclude_from_auto_plan"`
	Title               model.Opt[string]     `json:"title"`
	Done                model.Opt[bool]       `json:"done"`
	Priority            model.Opt[string]     `json:"priority"`
	ProjectID           model.Opt[int]        `json:"project_id"`
	ParentID            model.Opt[int]        `json:"parent_id"`
	DueDate             model.Opt[model.Date] `json:"due_date"`
	ScheduledFor        model.Opt[model.Date] `json:"scheduled_for"`
	Note                model.Opt[string]     `json:"note"`
	Repeat              model.Opt[string]     `json:"repeat"`
}

type ReorderTasksRequest struct {
	Scope service.ReorderScope `json:"scope"`
	IDs   []int                `json:"ids"`
}

// TaskDetailResponse — ответ GET /tasks/{id}: subtasks всегда есть, пусть и пустым массивом
// (в model.Task у него omitempty, чтобы не светиться в списках).
type TaskDetailResponse struct {
	model.Task
	Subtasks []model.Task `json:"subtasks"`
}

type ListTasksResponse struct {
	Items []model.Task `json:"items"`
	Total int          `json:"total"`
}

// notNull — у title/done/priority нет «пустого» значения, null для них — ошибка запроса.
func notNull[T any](o model.Opt[T], field string) (*T, error) {
	if o.Set && o.Value == nil {
		return nil, fmt.Errorf("%w: %s cannot be null", model.ErrInvalidBody, field)
	}
	return o.Value, nil
}

// time.Parse accepts some nonstandard zone offsets and separators.
var taskStartRFC3339 = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`)

func parseTaskStart(start *string) (*time.Time, error) {
	if start == nil {
		return nil, nil
	}
	value, err := time.Parse(time.RFC3339, *start)
	if err != nil || !taskStartRFC3339.MatchString(*start) {
		return nil, fmt.Errorf("%w: starts_at must be RFC 3339", model.ErrInvalidTaskTiming)
	}
	return &value, nil
}

func (req PatchTaskRequest) toPatch() (storage.TaskPatch, error) {
	title, err := notNull(req.Title, "title")
	if err != nil {
		return storage.TaskPatch{}, err
	}
	done, err := notNull(req.Done, "done")
	if err != nil {
		return storage.TaskPatch{}, err
	}
	priority, err := notNull(req.Priority, "priority")
	if err != nil {
		return storage.TaskPatch{}, err
	}
	start, err := parseTaskStart(req.StartsAt.Value)
	if err != nil {
		return storage.TaskPatch{}, err
	}
	pinned, err := notNull(req.Pinned, "pinned")
	if err != nil {
		return storage.TaskPatch{}, err
	}
	excluded, err := notNull(req.ExcludeFromAutoPlan, "exclude_from_auto_plan")
	if err != nil {
		return storage.TaskPatch{}, err
	}
	var revision *int64
	if req.Revision.Set {
		if req.Revision.Value == nil {
			return storage.TaskPatch{}, fmt.Errorf("%w: revision is required", model.ErrInvalidTaskTiming)
		}
		parsed, err := strconv.ParseInt(*req.Revision.Value, 10, 64)
		if err != nil || parsed < 0 || strconv.FormatInt(parsed, 10) != *req.Revision.Value {
			return storage.TaskPatch{}, fmt.Errorf("%w: invalid revision", model.ErrInvalidTaskTiming)
		}
		revision = &parsed
	}
	return storage.TaskPatch{
		ExpectedRevision:    revision,
		StartsAt:            model.Opt[time.Time]{Set: req.StartsAt.Set, Value: start},
		DurationMinutes:     req.DurationMinutes,
		Pinned:              pinned,
		ExcludeFromAutoPlan: excluded,
		Title:               title,
		Done:                done,
		Priority:            priority,
		ProjectID:           req.ProjectID,
		ParentID:            req.ParentID,
		DueDate:             req.DueDate,
		ScheduledFor:        req.ScheduledFor,
		Note:                req.Note,
		Repeat:              req.Repeat,
	}, nil
}

func parseListQuery(r *http.Request) (service.ListQuery, error) {
	q := r.URL.Query()
	lq := service.ListQuery{
		View:  q.Get("view"),
		Q:     q.Get("q"),
		Sort:  q.Get("sort"),
		Order: q.Get("order"),
	}
	var err error
	if lq.ProjectID, err = queryInt(q, "project_id"); err != nil {
		return lq, err
	}
	if lq.Done, err = queryBool(q, "done"); err != nil {
		return lq, err
	}
	if lq.From, err = queryDate(q, "from"); err != nil {
		return lq, err
	}
	if lq.To, err = queryDate(q, "to"); err != nil {
		return lq, err
	}
	if lq.Today, err = queryDate(q, "today"); err != nil {
		return lq, err
	}
	limit, err := queryInt(q, "limit")
	if err != nil {
		return lq, err
	}
	if limit != nil {
		lq.Limit = *limit
	}
	offset, err := queryInt(q, "offset")
	if err != nil {
		return lq, err
	}
	if offset != nil {
		lq.Offset = *offset
	}
	return lq, nil
}

// ListTasks — GET /tasks?view=...: только корневые задачи, total посчитан до пагинации.
func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request, userID int) {
	lq, err := parseListQuery(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	items, total, err := h.tasks.List(r.Context(), userID, lq)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ListTasksResponse{Items: items, Total: total})
}

// TaskCounts — GET /tasks/counts?today=: {"today": 3, "week": 5, …} для экрана «Списки».
func (h *Handler) TaskCounts(w http.ResponseWriter, r *http.Request, userID int) {
	today, err := queryDate(r.URL.Query(), "today")
	if err != nil {
		WriteError(w, err)
		return
	}
	counts, err := h.tasks.Counts(r.Context(), userID, today)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

// GetTask — GET /tasks/{id}: задача вместе с подзадачами.
func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request, userID int) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	task, err := h.tasks.Get(r.Context(), userID, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	subtasks := task.Subtasks
	if subtasks == nil {
		subtasks = []model.Task{}
	}
	writeJSON(w, http.StatusOK, TaskDetailResponse{Task: task, Subtasks: subtasks})
}

func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request, userID int) {
	var req CreateTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, err)
		return
	}
	start, err := parseTaskStart(req.StartsAt)
	if err != nil {
		WriteError(w, err)
		return
	}
	pinned, err := notNull(req.Pinned, "pinned")
	if err != nil {
		WriteError(w, err)
		return
	}
	excluded, err := notNull(req.ExcludeFromAutoPlan, "exclude_from_auto_plan")
	if err != nil {
		WriteError(w, err)
		return
	}
	task, err := h.tasks.Add(r.Context(), userID, storage.NewTask{
		TaskTiming: model.TaskTiming{
			StartsAt: start, DurationMinutes: req.DurationMinutes,
			Pinned: pinned != nil && *pinned, ExcludeFromAutoPlan: excluded != nil && *excluded,
		},
		Title:        req.Title,
		Priority:     req.Priority,
		ProjectID:    req.ProjectID,
		ParentID:     req.ParentID,
		DueDate:      req.DueDate,
		ScheduledFor: req.ScheduledFor,
		Repeat:       req.Repeat,
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) PatchTask(w http.ResponseWriter, r *http.Request, userID int) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	var req PatchTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, err)
		return
	}
	patch, err := req.toPatch()
	if err != nil {
		WriteError(w, err)
		return
	}
	task, err := h.tasks.Patch(r.Context(), userID, id, patch)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) DeleteTask(w http.ResponseWriter, r *http.Request, userID int) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	if err := h.tasks.Delete(r.Context(), userID, id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ReorderTasks(w http.ResponseWriter, r *http.Request, userID int) {
	var req ReorderTasksRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, err)
		return
	}
	if err := h.tasks.Reorder(r.Context(), userID, req.Scope, req.IDs); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
