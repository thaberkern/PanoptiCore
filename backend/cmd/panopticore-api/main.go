package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	// This controls the maxprocs environment variable in container runtimes.
	// see https://martin.baillie.id/wrote/gotchas-in-the-go-network-packages-defaults/#bonus-gomaxprocs-containers-and-the-cfs
	"go.uber.org/automaxprocs/maxprocs"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/log"
	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/server"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

const (
	appVersion      = "0.21.0"
	shutdownTimeout = 10 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		addr := os.Getenv("HTTP_ADDR")
		if addr == "" {
			addr = ":8080"
		}
		if strings.HasPrefix(addr, ":") {
			addr = "127.0.0.1" + addr
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + addr + "/api/v1/health")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == "-reset-admin" {
		if err := resetAdmin(context.Background(), os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "reset-admin:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	logger := log.New(
		log.WithLevel(os.Getenv("LOG_LEVEL")),
		log.WithSource(),
	)

	if err := run(logger); err != nil {
		logger.ErrorContext(context.Background(), "server stopped with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

// resetAdmin prints a one-time password for an existing admin (SPEC-0023).
func resetAdmin(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: panopticore-api -reset-admin <email>")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	repo, err := store.NewPostgresStore(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connecting to the database: %w", err)
	}
	defer repo.Close()

	password, err := store.ResetAdmin(ctx, repo, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("One-time password (valid for 7 days): %s\n", password)
	return nil
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	_, err := maxprocs.Set(maxprocs.Logger(func(s string, i ...interface{}) {
		logger.DebugContext(ctx, fmt.Sprintf(s, i...))
	}))
	if err != nil {
		return fmt.Errorf("setting max procs: %w", err)
	}

	if err := auth.ValidateProductionConfig(os.Getenv("APP_ENV"), os.Getenv("JWT_SECRET"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		return fmt.Errorf("production security check failed: %w", err)
	}

	var repo store.Repository
	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		pgStore, pgErr := store.NewPostgresStore(ctx, dbURL)
		if pgErr != nil {
			return fmt.Errorf("initializing postgres store: %w", pgErr)
		}
		defer pgStore.Close()
		repo = pgStore
		logger.InfoContext(ctx, "connected to PostgreSQL and applied migrations")
	} else {
		repo = store.NewMemoryStore()
		logger.WarnContext(ctx, "DATABASE_URL not set; running with in-memory store")
	}

	if err := store.SeedDefaults(ctx, repo, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		return fmt.Errorf("seeding defaults: %w", err)
	}

	snapshotInterval := 24 * time.Hour
	if rawInterval := os.Getenv("KPI_SNAPSHOT_INTERVAL"); rawInterval != "" {
		if rawInterval == "0" {
			snapshotInterval = 0
		} else if parsed, parseErr := time.ParseDuration(rawInterval); parseErr == nil {
			snapshotInterval = parsed
		}
	}
	kpi.StartSnapshotScheduler(ctx, logger, landscape.Today(repo), snapshotInterval)

	sealCheckInterval := 1 * time.Hour
	if rawSealInterval := os.Getenv("QUALITY_SEAL_CHECK_INTERVAL"); rawSealInterval != "" {
		if rawSealInterval == "0" {
			sealCheckInterval = 0
		} else if parsed, parseErr := time.ParseDuration(rawSealInterval); parseErr == nil {
			sealCheckInterval = parsed
		}
	}
	work := tasks.NewService(repo, logger, mail.NewFromEnv(), os.Getenv("APP_BASE_URL"), sealCheckInterval)

	technology := tech.NewService(repo, logger)

	authenticator := auth.NewLocalAuthenticator(repo, os.Getenv("JWT_SECRET"))

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := server.New(logger, server.Config{
		Addr:          addr,
		Version:       appVersion,
		Repo:          repo,
		Authenticator: authenticator,
		Technology:    technology,
		Tasks:         work,
	})
	technology.Start(ctx)
	work.Start(ctx)

	errCh := make(chan error, 1)
	go func() {
		logger.InfoContext(ctx, "starting panopticore-api", slog.String("addr", srv.Addr), slog.String("version", appVersion))
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logger.InfoContext(context.Background(), "shutting down panopticore-api")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
			return fmt.Errorf("shutting down http server: %w", shutdownErr)
		}
		return nil
	case serveErr := <-errCh:
		if serveErr != nil {
			return fmt.Errorf("listening on %s: %w", srv.Addr, serveErr)
		}
		return nil
	}
}
