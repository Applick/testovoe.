package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"testovoe/internal/model"
	"testovoe/internal/service"
)

type createTaskRequest struct {
	TeamID      int64   `json:"team_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	AssigneeID  *int64  `json:"assignee_id"`
	DueDate     *string `json:"due_date"`
}

func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var req createTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}

	var dueDatePtr *time.Time
	if req.DueDate != nil {
		parsed, err := time.Parse(time.RFC3339, *req.DueDate)
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid due_date format")
			return
		}
		dueDatePtr = &parsed
	}

	task, err := h.tasks.CreateTask(r.Context(), userID, service.CreateTaskInput{
		TeamID:      req.TeamID,
		Title:       req.Title,
		Description: req.Description,
		Status:      model.TaskStatus(req.Status),
		AssigneeID:  req.AssigneeID,
		DueDate:     dueDatePtr,
	})
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			respondError(w, http.StatusBadRequest, "invalid task data")
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusCreated, task)
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	var (
		teamID     *int64
		status     *model.TaskStatus
		assigneeID *int64
		page       = 1
		limit      = 20
	)

	if raw := q.Get("team_id"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			respondError(w, http.StatusBadRequest, "invalid team_id")
			return
		}
		teamID = &v
	}

	if raw := q.Get("status"); raw != "" {
		v := model.TaskStatus(raw)
		status = &v
	}

	if raw := q.Get("assignee_id"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			respondError(w, http.StatusBadRequest, "invalid assignee_id")
			return
		}
		assigneeID = &v
	}

	if raw := q.Get("page"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			page = v
		}
	}
	if raw := q.Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			limit = v
		}
	}

	res, err := h.tasks.ListTasks(r.Context(), userID, service.ListTasksInput{
		TeamID:     teamID,
		Status:     status,
		AssigneeID: assigneeID,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			respondError(w, http.StatusBadRequest, "invalid filters")
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusOK, res)
}

type updateTaskRequest struct {
	Title       *string       `json:"title"`
	Description *string       `json:"description"`
	Status      *string       `json:"status"`
	AssigneeID  OptionalInt64 `json:"assignee_id"`
	DueDate     OptionalTime  `json:"due_date"`
}

func (h *Handler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || taskID <= 0 {
		respondError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	var req updateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}

	var statusPtr *model.TaskStatus
	if req.Status != nil {
		s := model.TaskStatus(*req.Status)
		statusPtr = &s
	}

	var assigneeChange **int64
	if req.AssigneeID.Set {
		v := req.AssigneeID.Value
		assigneeChange = &v
	}
	var dueDateChange **time.Time
	if req.DueDate.Set {
		v := req.DueDate.Value
		dueDateChange = &v
	}

	task, err := h.tasks.UpdateTask(r.Context(), userID, taskID, service.UpdateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		Status:      statusPtr,
		AssigneeID:  assigneeChange,
		DueDate:     dueDateChange,
	})
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			respondError(w, http.StatusBadRequest, "invalid task update")
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, service.ErrNotFound):
			respondError(w, http.StatusNotFound, "task not found")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusOK, task)
}

func (h *Handler) TaskHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || taskID <= 0 {
		respondError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	history, err := h.tasks.TaskHistory(r.Context(), userID, taskID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, service.ErrNotFound):
			respondError(w, http.StatusNotFound, "task not found")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusOK, map[string]any{"items": history})
}

type createCommentRequest struct {
	Comment string `json:"comment"`
}

func (h *Handler) AddComment(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || taskID <= 0 {
		respondError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	var req createCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid json")
		return
	}

	comment, err := h.tasks.AddComment(r.Context(), userID, taskID, req.Comment)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			respondError(w, http.StatusBadRequest, "invalid comment")
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, service.ErrNotFound):
			respondError(w, http.StatusNotFound, "task not found")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusCreated, comment)
}

func (h *Handler) ListComments(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || taskID <= 0 {
		respondError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	page, limit := 1, 20
	if raw := r.URL.Query().Get("page"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			page = v
		}
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			limit = v
		}
	}

	comments, err := h.tasks.ListComments(r.Context(), userID, taskID, page, limit)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, service.ErrNotFound):
			respondError(w, http.StatusNotFound, "task not found")
		default:
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	respondJSON(w, http.StatusOK, map[string]any{"items": comments})
}
