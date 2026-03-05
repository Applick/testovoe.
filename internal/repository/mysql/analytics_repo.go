package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"testovoe/internal/model"
)

type AnalyticsRepository struct {
	db *sql.DB
}

func NewAnalyticsRepository(db *sql.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

func (r *AnalyticsRepository) TeamStats(ctx context.Context) ([]model.TeamStats, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT
			t.id,
			t.name,
			COALESCE(tm.member_count, 0) AS member_count,
			COALESCE(td.done_tasks_last_7d, 0) AS done_tasks_last_7d
		FROM teams t
		LEFT JOIN (
			SELECT team_id, COUNT(*) AS member_count
			FROM team_members
			GROUP BY team_id
		) tm ON tm.team_id = t.id
		LEFT JOIN (
			SELECT team_id, COUNT(*) AS done_tasks_last_7d
			FROM tasks
			WHERE status = 'done' AND updated_at >= (NOW() - INTERVAL 7 DAY)
			GROUP BY team_id
		) td ON td.team_id = t.id
		ORDER BY t.id`,
	)
	if err != nil {
		return nil, fmt.Errorf("team stats query: %w", err)
	}
	defer rows.Close()

	out := make([]model.TeamStats, 0)
	for rows.Next() {
		var s model.TeamStats
		if err := rows.Scan(&s.TeamID, &s.TeamName, &s.MemberCount, &s.DoneTasksLast7d); err != nil {
			return nil, fmt.Errorf("scan team stats: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate team stats: %w", err)
	}
	return out, nil
}

func (r *AnalyticsRepository) TopCreatorsByMonth(ctx context.Context, from, to time.Time) ([]model.TeamTopCreator, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`WITH task_counts AS (
			SELECT
				t.team_id,
				u.id AS user_id,
				u.name AS user_name,
				COUNT(*) AS created_tasks
			FROM tasks t
			JOIN users u ON u.id = t.created_by
			WHERE t.created_at >= ? AND t.created_at < ?
			GROUP BY t.team_id, u.id, u.name
		), ranked AS (
			SELECT
				team_id,
				user_id,
				user_name,
				created_tasks,
				ROW_NUMBER() OVER (PARTITION BY team_id ORDER BY created_tasks DESC, user_id ASC) AS rnk
			FROM task_counts
		)
		SELECT team_id, user_id, user_name, created_tasks, rnk
		FROM ranked
		WHERE rnk <= 3
		ORDER BY team_id, rnk`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("top creators query: %w", err)
	}
	defer rows.Close()

	out := make([]model.TeamTopCreator, 0)
	for rows.Next() {
		var item model.TeamTopCreator
		if err := rows.Scan(&item.TeamID, &item.UserID, &item.UserName, &item.CreatedTask, &item.Rank); err != nil {
			return nil, fmt.Errorf("scan top creator: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate top creators: %w", err)
	}
	return out, nil
}
