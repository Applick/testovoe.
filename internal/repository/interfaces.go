package repository

import (
	"context"
	"time"

	"testovoe/internal/model"
)

type UserRepository interface {
	Create(ctx context.Context, u *model.User) error
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	GetByID(ctx context.Context, id int64) (*model.User, error)
}

type TeamRepository interface {
	Create(ctx context.Context, t *model.Team) error
	GetByID(ctx context.Context, teamID int64) (*model.Team, error)
	AddMember(ctx context.Context, teamID, userID int64, role model.TeamRole) error
	ListByUser(ctx context.Context, userID int64) ([]model.Team, error)
	GetMemberRole(ctx context.Context, teamID, userID int64) (model.TeamRole, error)
	IsMember(ctx context.Context, teamID, userID int64) (bool, error)
}

type TaskFilter struct {
	TeamID     *int64
	Status     *model.TaskStatus
	AssigneeID *int64
	Page       int
	Limit      int
	Requester  int64
}

type TaskUpdate struct {
	Title       *string
	Description *string
	Status      *model.TaskStatus
	AssigneeID  **int64
	DueDate     **time.Time
}

type TaskRepository interface {
	Create(ctx context.Context, task *model.Task) error
	List(ctx context.Context, f TaskFilter) ([]model.Task, error)
	Count(ctx context.Context, f TaskFilter) (int64, error)
	GetByID(ctx context.Context, taskID int64) (*model.Task, error)
	Update(ctx context.Context, taskID int64, upd TaskUpdate, changedBy int64) (*model.Task, []model.TaskHistory, error)
	GetHistory(ctx context.Context, taskID int64) ([]model.TaskHistory, error)
	AddComment(ctx context.Context, c *model.TaskComment) error
	ListComments(ctx context.Context, taskID int64, limit, offset int) ([]model.TaskComment, error)
	FindAssigneeIntegrityIssues(ctx context.Context) ([]model.Task, error)
}

type AnalyticsRepository interface {
	TeamStats(ctx context.Context) ([]model.TeamStats, error)
	TopCreatorsByMonth(ctx context.Context, from, to time.Time) ([]model.TeamTopCreator, error)
}
