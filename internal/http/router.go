package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	authpkg "testovoe/internal/auth"
	mw "testovoe/internal/http/middleware"
)

type RouterOptions struct {
	Logger                *slog.Logger
	JWTManager            *authpkg.JWTManager
	RateRequestsPerMinute int
	Metrics               *mw.Metrics
}

func NewRouter(h *Handler, opts RouterOptions) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.NoCache)
	r.Use(mw.Recover(opts.Logger))
	r.Use(opts.Metrics.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Handle("/metrics", promhttp.Handler())

	rateLimiter := mw.NewRateLimiter(opts.RateRequestsPerMinute)

	r.Route("/api/v1", func(r chi.Router) {
		r.With(rateLimiter.Middleware).Post("/register", h.Register)
		r.With(rateLimiter.Middleware).Post("/login", h.Login)

		r.Group(func(r chi.Router) {
			r.Use(mw.JWTAuth(opts.JWTManager))
			r.Use(rateLimiter.Middleware)

			r.Post("/teams", h.CreateTeam)
			r.Get("/teams", h.ListTeams)
			r.Post("/teams/{id}/invite", h.InviteToTeam)

			r.Post("/tasks", h.CreateTask)
			r.Get("/tasks", h.ListTasks)
			r.Put("/tasks/{id}", h.UpdateTask)
			r.Get("/tasks/{id}/history", h.TaskHistory)
			r.Post("/tasks/{id}/comments", h.AddComment)
			r.Get("/tasks/{id}/comments", h.ListComments)

			r.Get("/analytics/team-stats", h.TeamStats)
			r.Get("/analytics/top-creators", h.TopCreators)
			r.Get("/analytics/integrity/issues", h.IntegrityIssues)
		})
	})

	return r
}
