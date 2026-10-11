package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/config"
	"github.com/aadityya4real/sentinel/backend/internal/database"
	"github.com/aadityya4real/sentinel/backend/internal/logger"
	"github.com/aadityya4real/sentinel/backend/internal/redis"
	"go.uber.org/zap"
)

const startupTimeout = 15 * time.Second
const httpShutdownTimeout = 20 * time.Second

// App owns the long-lived dependencies and HTTP server for the Sentinel process.
type App struct {
	cfg   *config.Config
	log   *zap.Logger
	db    *database.Database
	redis *redis.Redis
	deps  *Dependencies
}

// New validates configuration and builds the application and all of its dependencies.
func New(cfg *config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	log, err := logger.New()
	if err != nil {
		return nil, err
	}

	app := &App{cfg: cfg, log: log}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelStartup()

	db, err := database.New(startupCtx, cfg.DatabaseURL)
	if err != nil {
		app.cleanup()
		return nil, err
	}
	app.db = db

	if err := db.ApplyMigrations(startupCtx); err != nil {
		app.cleanup()
		return nil, err
	}

	redisClient, err := redis.New(startupCtx, cfg.RedisAddress, cfg.RedisPassword)
	if err != nil {
		app.cleanup()
		return nil, err
	}
	app.redis = redisClient

	deps, err := buildDependencies(cfg, db, redisClient, log)
	if err != nil {
		app.cleanup()
		return nil, err
	}
	app.deps = deps

	return app, nil
}

// Run starts the HTTP server and blocks until a shutdown signal is received.
func (a *App) Run() error {
	addr := ":" + a.cfg.Port
	httpServer := buildHTTPServer(a.deps, a.cfg, a.log, addr)

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		a.cleanup()
		return err
	}
	return serveHTTP(shutdownCtx, httpServer, listener, a.log, a.cleanup)
}

func serveHTTP(ctx context.Context, httpServer *http.Server, listener net.Listener, logger *zap.Logger, cleanup func()) error {
	return serveHTTPWithTimeout(ctx, httpServer, listener, logger, cleanup, httpShutdownTimeout)
}

func serveHTTPWithTimeout(ctx context.Context, httpServer *http.Server, listener net.Listener, logger *zap.Logger, cleanup func(), timeout time.Duration) error {
	defer cleanup()
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("Sentinel server starting", zap.String("address", listener.Addr().String()))
		serverErrors <- httpServer.Serve(listener)
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	gracefulCtx, cancelGraceful := context.WithTimeout(context.Background(), timeout)
	defer cancelGraceful()
	var shutdownErr error
	if err := httpServer.Shutdown(gracefulCtx); err != nil {
		shutdownErr = err
		logger.Error("graceful HTTP shutdown; forcing remaining connections closed", zap.Error(err))
		_ = httpServer.Close()
	}

	if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}

// cleanup releases all owned infrastructure connections. Safe to call multiple times.
func (a *App) cleanup() {
	if a.deps != nil && a.deps.Hub != nil {
		a.deps.Hub.Close()
	}
	if a.redis != nil {
		if err := a.redis.Close(); err != nil {
			a.log.Error("close Redis", zap.Error(err))
		}
		a.redis = nil
	}
	if a.db != nil {
		a.db.Close()
		a.db = nil
	}
	_ = a.log.Sync()
}
