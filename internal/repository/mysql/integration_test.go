//go:build integration

package mysql

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"testovoe/internal/config"
	"testovoe/internal/db"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setupMySQLContainer(t *testing.T) (context.Context, *TeamRepository, *TaskRepository, *AnalyticsRepository, func()) {
	t.Helper()
	if testing.Short() {
		t.Skip("skip integration in short mode")
	}
	if os.Getenv("SKIP_INTEGRATION") == "1" {
		t.Skip("SKIP_INTEGRATION=1")
	}
	defer func() {
		if r := recover(); r != nil {
			t.Skipf("skip integration: docker environment unsupported (%v)", r)
		}
	}()
	ctx := context.Background()

	req := tc.ContainerRequest{
		Image: "mysql:8.4",
		Env: map[string]string{
			"MYSQL_ROOT_PASSWORD": "root",
			"MYSQL_DATABASE":      "taskdb",
			"MYSQL_USER":          "app",
			"MYSQL_PASSWORD":      "app",
		},
		ExposedPorts: []string{"3306/tcp"},
		WaitingFor: wait.ForAll(
			wait.ForListeningPort("3306/tcp"),
			wait.ForLog("ready for connections"),
		).WithStartupTimeout(2 * time.Minute),
	}

	container, err := tc.GenericContainer(ctx, tc.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Skipf("skip integration: cannot start mysql container: %v", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = container.Terminate(ctx)
		t.Fatalf("container host: %v", err)
	}
	port, err := container.MappedPort(ctx, "3306/tcp")
	if err != nil {
		_ = container.Terminate(ctx)
		t.Fatalf("container mapped port: %v", err)
	}

	cfg := config.MySQLConfig{
		DSN:             fmt.Sprintf("app:app@tcp(%s:%s)/taskdb?parseTime=true&multiStatements=true&charset=utf8mb4", host, port.Port()),
		MaxOpenConns:    10,
		MaxIdleConns:    10,
		ConnMaxLifetime: 1 * time.Minute,
	}

	sqlDB, err := db.NewMySQL(ctx, cfg)
	if err != nil {
		_ = container.Terminate(ctx)
		t.Fatalf("connect mysql: %v", err)
	}

	migrationsDir := filepath.Join("..", "..", "..", "migrations")
	if err := db.RunMigrations(ctx, sqlDB, migrationsDir); err != nil {
		_ = sqlDB.Close()
		_ = container.Terminate(ctx)
		t.Fatalf("apply migrations: %v", err)
	}

	cleanup := func() {
		_ = sqlDB.Close()
		_ = container.Terminate(ctx)
	}

	return ctx, NewTeamRepository(sqlDB), NewTaskRepository(sqlDB), NewAnalyticsRepository(sqlDB), cleanup
}

func seedData(t *testing.T, ctx context.Context, teamRepo *TeamRepository, taskRepo *TaskRepository) {
	t.Helper()

	db := teamRepo.db
	_, err := db.ExecContext(ctx, `
		INSERT INTO users (id, email, name, password_hash) VALUES
		(1, 'u1@test.local', 'U1', 'h1'),
		(2, 'u2@test.local', 'U2', 'h2'),
		(3, 'u3@test.local', 'U3', 'h3'),
		(4, 'u4@test.local', 'U4', 'h4');
	`)
	if err != nil {
		t.Fatalf("seed users: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO teams (id, name, created_by) VALUES
		(10, 'Team A', 1),
		(20, 'Team B', 2);
	`)
	if err != nil {
		t.Fatalf("seed teams: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO team_members (team_id, user_id, role) VALUES
		(10, 1, 'owner'),
		(10, 2, 'member'),
		(20, 2, 'owner'),
		(20, 3, 'member');
	`)
	if err != nil {
		t.Fatalf("seed members: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO tasks (id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at) VALUES
		(100, 10, 'A1', 'd', 'done', 1, 1, NOW() - INTERVAL 1 DAY, NOW() - INTERVAL 1 DAY),
		(101, 10, 'A2', 'd', 'done', 2, 1, NOW() - INTERVAL 8 DAY, NOW() - INTERVAL 8 DAY),
		(102, 10, 'A3', 'd', 'todo', 2, 2, NOW() - INTERVAL 2 DAY, NOW() - INTERVAL 2 DAY),
		(103, 20, 'B1', 'd', 'done', 3, 2, NOW() - INTERVAL 1 DAY, NOW() - INTERVAL 1 DAY),
		(104, 10, 'Invalid assignee', 'd', 'todo', 3, 1, NOW() - INTERVAL 1 DAY, NOW() - INTERVAL 1 DAY),
		(105, 10, 'A4', 'd', 'todo', 1, 1, NOW() - INTERVAL 2 DAY, NOW() - INTERVAL 2 DAY),
		(106, 10, 'A5', 'd', 'todo', 1, 1, NOW() - INTERVAL 2 DAY, NOW() - INTERVAL 2 DAY),
		(107, 10, 'A6', 'd', 'todo', 1, 1, NOW() - INTERVAL 2 DAY, NOW() - INTERVAL 2 DAY),
		(108, 20, 'B2', 'd', 'todo', 2, 2, NOW() - INTERVAL 3 DAY, NOW() - INTERVAL 3 DAY),
		(109, 20, 'B3', 'd', 'todo', 3, 2, NOW() - INTERVAL 3 DAY, NOW() - INTERVAL 3 DAY),
		(110, 20, 'B4', 'd', 'todo', 3, 3, NOW() - INTERVAL 3 DAY, NOW() - INTERVAL 3 DAY),
		(111, 20, 'B5', 'd', 'todo', 3, 3, NOW() - INTERVAL 3 DAY, NOW() - INTERVAL 3 DAY);
	`)
	if err != nil {
		t.Fatalf("seed tasks: %v", err)
	}

	_ = taskRepo
}

func TestAnalyticsAndIntegrityQueries(t *testing.T) {
	ctx, teamRepo, taskRepo, analyticsRepo, cleanup := setupMySQLContainer(t)
	defer cleanup()
	seedData(t, ctx, teamRepo, taskRepo)

	stats, err := analyticsRepo.TeamStats(ctx)
	if err != nil {
		t.Fatalf("team stats query failed: %v", err)
	}
	if len(stats) < 2 {
		t.Fatalf("expected at least 2 team stats rows, got %d", len(stats))
	}

	var teamAFound bool
	for _, s := range stats {
		if s.TeamID == 10 {
			teamAFound = true
			if s.MemberCount != 2 {
				t.Fatalf("team 10 member count expected 2, got %d", s.MemberCount)
			}
			if s.DoneTasksLast7d != 1 {
				t.Fatalf("team 10 done in 7d expected 1, got %d", s.DoneTasksLast7d)
			}
		}
	}
	if !teamAFound {
		t.Fatal("team 10 stats not found")
	}

	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	top, err := analyticsRepo.TopCreatorsByMonth(ctx, from, to)
	if err != nil {
		t.Fatalf("top creators query failed: %v", err)
	}
	if len(top) == 0 {
		t.Fatal("expected non-empty top creators")
	}
	for _, row := range top {
		if row.Rank < 1 || row.Rank > 3 {
			t.Fatalf("rank must be 1..3, got %d", row.Rank)
		}
	}

	issues, err := taskRepo.FindAssigneeIntegrityIssues(ctx)
	if err != nil {
		t.Fatalf("integrity query failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatal("expected integrity issues")
	}

	foundInvalid := false
	for _, it := range issues {
		if it.ID == 104 {
			foundInvalid = true
			break
		}
	}
	if !foundInvalid {
		t.Fatal("expected task 104 in integrity issues")
	}
}
