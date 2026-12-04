package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/config"
	"github.com/proteus/proteus-mock-server/apps/server/internal/health"
	"github.com/proteus/proteus-mock-server/apps/server/internal/importer"
	"github.com/proteus/proteus-mock-server/apps/server/internal/mock"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/realtime"
	"github.com/proteus/proteus-mock-server/apps/server/internal/requestlog"
	"github.com/proteus/proteus-mock-server/apps/server/internal/retention"
	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
	"github.com/proteus/proteus-mock-server/apps/server/internal/web"
)

const shutdownTimeout = 10 * time.Second

// realtimeHub holds the SSE/WebSocket clients; main closes it on shutdown so
// long-lived connections do not hold up srv.Shutdown.
var realtimeHub *realtime.Hub

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database error: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := store.Migrate(db); err != nil {
		fmt.Fprintf(os.Stderr, "migration error: %v\n", err)
		os.Exit(1)
	}

	r, logRepo := newRouter(cfg, db)

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	srv.RegisterOnShutdown(realtimeHub.Close)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	retentionDone := retention.Start(ctx, logRepo,
		retention.DefaultInterval, retention.DefaultMaxAge, slog.Default())
	// Wait for the retention job on every exit path of main (it stops when ctx is cancelled).
	defer func() {
		stop()
		<-retentionDone
	}()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	fmt.Fprintf(os.Stderr, "listening on %s\n", srv.Addr)

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "server error: %v\n", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(os.Stderr, "shutdown error: %v\n", err)
			os.Exit(1)
		}
	}
}

// newRouter wires every route of the server. It also returns the request log
// repository so main can run the retention job on it.
func newRouter(cfg config.Config, db *sql.DB) (http.Handler, *requestlog.RequestLogRepository) {
	r := chi.NewRouter()
	health.Mount(r)
	users := auth.NewUserRepository(db)
	auth.NewRegisterHandler(users, cfg.SignupEnabled).Mount(r)
	refreshTokens := auth.NewRefreshTokenRepository(db)
	auth.NewLoginHandler(users, refreshTokens, cfg.JWTSecret,
		cfg.AccessTokenTTL, cfg.RefreshTokenTTL).Mount(r)
	auth.NewRefreshHandler(auth.NewRefreshService(users, refreshTokens, cfg.JWTSecret,
		cfg.AccessTokenTTL, cfg.RefreshTokenTTL), cfg.AccessTokenTTL, cfg.RefreshTokenTTL).Mount(r)

	ruleRepo := rule.NewRuleRepository(db)
	ruleRuntime := rule.NewRuntime()
	projectRepo := project.NewProjectRepository(db)
	logRepo := requestlog.NewRequestLogRepository(db)
	hub := requestlog.NewHub()

	mock.NewMockHandler(ruleRepo).WithRuntime(ruleRuntime).WithProxy(projectRepo).WithRecorder(requestlog.NewRecorder(logRepo, hub)).Mount(r)

	channelRepo := realtime.NewRepository(db)
	realtimeHub = realtime.NewHub()
	realtime.NewStreamHandler(channelRepo, realtimeHub).Mount(r)

	r.Route("/api", func(r chi.Router) {
		r.Use(auth.Authenticate(cfg.JWTSecret))
		project.NewProjectHandler(projectRepo).Mount(r)
		project.NewMemberHandler(projectRepo, project.NewProjectMemberRepository(db)).Mount(r)
		importer.NewHandler(projectRepo, ruleRepo).Mount(r)
		rule.NewRuleHandler(projectRepo, ruleRepo).WithRuntime(ruleRuntime).Mount(r)
		requestlog.NewLogHandler(projectRepo, logRepo, hub).Mount(r)
		realtime.NewHandler(projectRepo, channelRepo, realtimeHub).Mount(r)
	})

	// Everything else is the embedded dashboard (single page app).
	r.NotFound(web.Handler().ServeHTTP)
	return r, logRepo
}
