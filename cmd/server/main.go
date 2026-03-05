package main

import (
	"context"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"testovoe/internal/auth"
	"testovoe/internal/cache"
	"testovoe/internal/config"
	"testovoe/internal/db"
	"testovoe/internal/email"
	httpapi "testovoe/internal/http"
	mw "testovoe/internal/http/middleware"
	mysqlrepo "testovoe/internal/repository/mysql"
	"testovoe/internal/service"
)

func main() {
	rand.Seed(time.Now().UnixNano())
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config/config.yaml"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	mysqlDB, err := db.NewMySQL(ctx, cfg.MySQL)
	if err != nil {
		logger.Error("mysql init failed", "error", err)
		os.Exit(1)
	}
	defer mysqlDB.Close()

	if cfg.MySQL.AutoMigrate {
		if err := db.RunMigrations(ctx, mysqlDB, "migrations"); err != nil {
			logger.Error("run migrations failed", "error", err)
			os.Exit(1)
		}
	}

	redisCache := cache.NewRedisCache(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	if err := redisCache.Ping(ctx); err != nil {
		logger.Error("redis init failed", "error", err)
		os.Exit(1)
	}
	defer redisCache.Close()

	userRepo := mysqlrepo.NewUserRepository(mysqlDB)
	teamRepo := mysqlrepo.NewTeamRepository(mysqlDB)
	taskRepo := mysqlrepo.NewTaskRepository(mysqlDB)
	analyticsRepo := mysqlrepo.NewAnalyticsRepository(mysqlDB)

	jwtManager := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.TTL)
	emailSvc := email.NewMockService(cfg.Email.FailureRate, cfg.Email.Timeout)

	authSvc := service.NewAuthService(userRepo, jwtManager)
	teamSvc := service.NewTeamService(teamRepo, userRepo, emailSvc)
	taskSvc := service.NewTaskService(taskRepo, teamRepo, redisCache, time.Duration(cfg.Redis.TTL)*time.Second)
	analyticsSvc := service.NewAnalyticsService(analyticsRepo, teamRepo)

	handler := httpapi.NewHandler(authSvc, teamSvc, taskSvc, analyticsSvc)
	metrics := mw.NewMetrics()

	router := httpapi.NewRouter(handler, httpapi.RouterOptions{
		Logger:                logger,
		JWTManager:            jwtManager,
		RateRequestsPerMinute: cfg.RateLimit.RequestsPerMinute,
		Metrics:               metrics,
	})

	server := &http.Server{
		Addr:         cfg.Server.Port,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		logger.Info("server started", "addr", cfg.Server.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	logger.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		_ = server.Close()
	}
	logger.Info("server stopped")
}
