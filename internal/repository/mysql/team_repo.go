package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"testovoe/internal/model"
)

type TeamRepository struct {
	db *sql.DB
}

func NewTeamRepository(db *sql.DB) *TeamRepository {
	return &TeamRepository{db: db}
}

func (r *TeamRepository) Create(ctx context.Context, t *model.Team) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx create team: %w", err)
	}

	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO teams(name, created_by) VALUES(?, ?)`,
		t.Name, t.CreatedBy,
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("insert team: %w", err)
	}
	teamID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("last insert team id: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO team_members(team_id, user_id, role) VALUES(?, ?, ?)`,
		teamID, t.CreatedBy, model.RoleOwner,
	); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("insert owner member: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create team: %w", err)
	}
	t.ID = teamID
	return nil
}

func (r *TeamRepository) GetByID(ctx context.Context, teamID int64) (*model.Team, error) {
	var t model.Team
	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, name, created_by, created_at FROM teams WHERE id = ?`,
		teamID,
	).Scan(&t.ID, &t.Name, &t.CreatedBy, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get team by id: %w", err)
	}
	return &t, nil
}

func (r *TeamRepository) AddMember(ctx context.Context, teamID, userID int64, role model.TeamRole) error {
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO team_members(team_id, user_id, role) VALUES(?, ?, ?) 
         ON DUPLICATE KEY UPDATE role = VALUES(role)`,
		teamID, userID, role,
	)
	if err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	return nil
}

func (r *TeamRepository) ListByUser(ctx context.Context, userID int64) ([]model.Team, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT t.id, t.name, t.created_by, t.created_at
         FROM teams t
         JOIN team_members tm ON tm.team_id = t.id
         WHERE tm.user_id = ?
         ORDER BY t.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list teams by user: %w", err)
	}
	defer rows.Close()

	teams := make([]model.Team, 0)
	for rows.Next() {
		var t model.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan team: %w", err)
		}
		teams = append(teams, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate teams: %w", err)
	}
	return teams, nil
}

func (r *TeamRepository) GetMemberRole(ctx context.Context, teamID, userID int64) (model.TeamRole, error) {
	var role model.TeamRole
	err := r.db.QueryRowContext(
		ctx,
		`SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`,
		teamID, userID,
	).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get member role: %w", err)
	}
	return role, nil
}

func (r *TeamRepository) IsMember(ctx context.Context, teamID, userID int64) (bool, error) {
	var one int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT 1 FROM team_members WHERE team_id = ? AND user_id = ?`,
		teamID, userID,
	).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("is member: %w", err)
	}
	return true, nil
}
