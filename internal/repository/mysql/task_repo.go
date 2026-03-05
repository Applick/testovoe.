package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"testovoe/internal/model"
	"testovoe/internal/repository"
)

type TaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(row taskScanner) (model.Task, error) {
	var t model.Task
	var assignee sql.NullInt64
	var dueDate sql.NullTime

	err := row.Scan(
		&t.ID, &t.TeamID, &t.Title, &t.Description, &t.Status, &assignee, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt, &dueDate,
	)
	if err != nil {
		return model.Task{}, err
	}
	if assignee.Valid {
		v := assignee.Int64
		t.AssigneeID = &v
	}
	if dueDate.Valid {
		d := dueDate.Time
		t.DueDate = &d
	}
	return t, nil
}

func buildTaskFilterSQL(f repository.TaskFilter) (string, []any) {
	query := `
		FROM tasks t
		JOIN team_members tm_req ON tm_req.team_id = t.team_id AND tm_req.user_id = ?
	`
	args := []any{f.Requester}
	conds := make([]string, 0, 3)

	if f.TeamID != nil {
		conds = append(conds, "t.team_id = ?")
		args = append(args, *f.TeamID)
	}
	if f.Status != nil {
		conds = append(conds, "t.status = ?")
		args = append(args, *f.Status)
	}
	if f.AssigneeID != nil {
		conds = append(conds, "t.assignee_id = ?")
		args = append(args, *f.AssigneeID)
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	return query, args
}

func (r *TaskRepository) Create(ctx context.Context, task *model.Task) error {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO tasks(team_id, title, description, status, assignee_id, created_by, due_date)
         VALUES(?,?,?,?,?,?,?)`,
		task.TeamID,
		task.Title,
		task.Description,
		task.Status,
		task.AssigneeID,
		task.CreatedBy,
		task.DueDate,
	)
	if err != nil {
		return fmt.Errorf("create task: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("last insert task id: %w", err)
	}
	task.ID = id
	return nil
}

func (r *TaskRepository) List(ctx context.Context, f repository.TaskFilter) ([]model.Task, error) {
	filterSQL, args := buildTaskFilterSQL(f)
	query := `
		SELECT t.id, t.team_id, t.title, t.description, t.status, t.assignee_id, t.created_by, t.created_at, t.updated_at, t.due_date
	` + filterSQL + ` ORDER BY t.created_at DESC LIMIT ? OFFSET ?`
	args = append(args, f.Limit, (f.Page-1)*f.Limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	out := make([]model.Task, 0, f.Limit)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return out, nil
}

func (r *TaskRepository) Count(ctx context.Context, f repository.TaskFilter) (int64, error) {
	filterSQL, args := buildTaskFilterSQL(f)
	query := `SELECT COUNT(*)` + filterSQL

	var count int64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count tasks: %w", err)
	}
	return count, nil
}

func (r *TaskRepository) GetByID(ctx context.Context, taskID int64) (*model.Task, error) {
	t, err := scanTask(r.db.QueryRowContext(
		ctx,
		`SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at, due_date
         FROM tasks WHERE id = ?`,
		taskID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get task by id: %w", err)
	}
	return &t, nil
}

func (r *TaskRepository) Update(ctx context.Context, taskID int64, upd repository.TaskUpdate, changedBy int64) (*model.Task, []model.TaskHistory, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin update task tx: %w", err)
	}

	var current model.Task
	var assignee sql.NullInt64
	var dueDate sql.NullTime
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at, due_date 
         FROM tasks WHERE id = ? FOR UPDATE`,
		taskID,
	).Scan(&current.ID, &current.TeamID, &current.Title, &current.Description, &current.Status, &assignee, &current.CreatedBy, &current.CreatedAt, &current.UpdatedAt, &dueDate)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return nil, nil, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, nil, fmt.Errorf("select task for update: %w", err)
	}
	if assignee.Valid {
		current.AssigneeID = &assignee.Int64
	}
	if dueDate.Valid {
		d := dueDate.Time
		current.DueDate = &d
	}

	setClauses := make([]string, 0)
	args := make([]any, 0)
	history := make([]model.TaskHistory, 0)

	if upd.Title != nil && *upd.Title != current.Title {
		setClauses = append(setClauses, "title = ?")
		args = append(args, *upd.Title)
		history = append(history, model.TaskHistory{
			TaskID:    taskID,
			FieldName: "title",
			OldValue:  current.Title,
			NewValue:  *upd.Title,
		})
		current.Title = *upd.Title
	}

	if upd.Description != nil && *upd.Description != current.Description {
		setClauses = append(setClauses, "description = ?")
		args = append(args, *upd.Description)
		history = append(history, model.TaskHistory{
			TaskID:    taskID,
			FieldName: "description",
			OldValue:  current.Description,
			NewValue:  *upd.Description,
		})
		current.Description = *upd.Description
	}

	if upd.Status != nil && *upd.Status != current.Status {
		setClauses = append(setClauses, "status = ?")
		args = append(args, *upd.Status)
		history = append(history, model.TaskHistory{
			TaskID:    taskID,
			FieldName: "status",
			OldValue:  string(current.Status),
			NewValue:  string(*upd.Status),
		})
		current.Status = *upd.Status
	}

	if upd.AssigneeID != nil {
		var oldVal, newVal string
		if current.AssigneeID == nil {
			oldVal = "null"
		} else {
			oldVal = fmt.Sprintf("%d", *current.AssigneeID)
		}

		if *upd.AssigneeID == nil {
			setClauses = append(setClauses, "assignee_id = ?")
			args = append(args, nil)
			newVal = "null"
			current.AssigneeID = nil
		} else {
			setClauses = append(setClauses, "assignee_id = ?")
			args = append(args, **upd.AssigneeID)
			newVal = fmt.Sprintf("%d", **upd.AssigneeID)
			v := **upd.AssigneeID
			current.AssigneeID = &v
		}

		if oldVal != newVal {
			history = append(history, model.TaskHistory{
				TaskID:    taskID,
				FieldName: "assignee_id",
				OldValue:  oldVal,
				NewValue:  newVal,
			})
		}
	}

	if upd.DueDate != nil {
		var oldVal, newVal string
		if current.DueDate == nil {
			oldVal = "null"
		} else {
			oldVal = current.DueDate.UTC().Format(time.RFC3339)
		}

		if *upd.DueDate == nil {
			setClauses = append(setClauses, "due_date = ?")
			args = append(args, nil)
			newVal = "null"
			current.DueDate = nil
		} else {
			setClauses = append(setClauses, "due_date = ?")
			args = append(args, **upd.DueDate)
			newVal = (**upd.DueDate).UTC().Format(time.RFC3339)
			v := **upd.DueDate
			current.DueDate = &v
		}

		if oldVal != newVal {
			history = append(history, model.TaskHistory{
				TaskID:    taskID,
				FieldName: "due_date",
				OldValue:  oldVal,
				NewValue:  newVal,
			})
		}
	}

	if len(setClauses) > 0 {
		setClauses = append(setClauses, "updated_at = NOW()")
		query := "UPDATE tasks SET " + strings.Join(setClauses, ", ") + " WHERE id = ?"
		args = append(args, taskID)
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			_ = tx.Rollback()
			return nil, nil, fmt.Errorf("update task: %w", err)
		}
	}

	for i := range history {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO task_history(task_id, field_name, old_value, new_value, changed_by) VALUES(?,?,?,?,?)`,
			history[i].TaskID, history[i].FieldName, history[i].OldValue, history[i].NewValue, changedBy,
		); err != nil {
			_ = tx.Rollback()
			return nil, nil, fmt.Errorf("insert task history: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit update task: %w", err)
	}

	updated, err := r.GetByID(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	return updated, history, nil
}

func (r *TaskRepository) GetHistory(ctx context.Context, taskID int64) ([]model.TaskHistory, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, task_id, field_name, old_value, new_value, changed_by, changed_at
         FROM task_history WHERE task_id = ? ORDER BY changed_at DESC, id DESC`,
		taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("get task history: %w", err)
	}
	defer rows.Close()

	out := make([]model.TaskHistory, 0)
	for rows.Next() {
		var h model.TaskHistory
		if err := rows.Scan(&h.ID, &h.TaskID, &h.FieldName, &h.OldValue, &h.NewValue, &h.ChangedBy, &h.ChangedAt); err != nil {
			return nil, fmt.Errorf("scan task history: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task history: %w", err)
	}
	return out, nil
}

func (r *TaskRepository) AddComment(ctx context.Context, c *model.TaskComment) error {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO task_comments(task_id, user_id, comment) VALUES(?,?,?)`,
		c.TaskID, c.UserID, c.Comment,
	)
	if err != nil {
		return fmt.Errorf("add task comment: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("last insert comment id: %w", err)
	}
	c.ID = id
	return nil
}

func (r *TaskRepository) ListComments(ctx context.Context, taskID int64, limit, offset int) ([]model.TaskComment, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, task_id, user_id, comment, created_at
         FROM task_comments
         WHERE task_id = ?
         ORDER BY created_at DESC
         LIMIT ? OFFSET ?`,
		taskID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	out := make([]model.TaskComment, 0)
	for rows.Next() {
		var c model.TaskComment
		if err := rows.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Comment, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate comments: %w", err)
	}
	return out, nil
}

func (r *TaskRepository) FindAssigneeIntegrityIssues(ctx context.Context) ([]model.Task, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT t.id, t.team_id, t.title, t.description, t.status, t.assignee_id, t.created_by, t.created_at, t.updated_at, t.due_date
         FROM tasks t
         LEFT JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = t.assignee_id
         WHERE t.assignee_id IS NOT NULL AND tm.user_id IS NULL`,
	)
	if err != nil {
		return nil, fmt.Errorf("find integrity issues: %w", err)
	}
	defer rows.Close()

	out := make([]model.Task, 0, 16)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan integrity task: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate integrity tasks: %w", err)
	}
	return out, nil
}
