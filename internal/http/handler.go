package httpapi

import "testovoe/internal/service"

type Handler struct {
	auth      *service.AuthService
	teams     *service.TeamService
	tasks     *service.TaskService
	analytics *service.AnalyticsService
}

func NewHandler(
	auth *service.AuthService,
	teams *service.TeamService,
	tasks *service.TaskService,
	analytics *service.AnalyticsService,
) *Handler {
	return &Handler{
		auth:      auth,
		teams:     teams,
		tasks:     tasks,
		analytics: analytics,
	}
}
