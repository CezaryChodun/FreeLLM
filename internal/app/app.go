package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cezarychodun/freellms/internal/config"
	"github.com/cezarychodun/freellms/internal/database"
	apphttp "github.com/cezarychodun/freellms/internal/http"
	"github.com/cezarychodun/freellms/internal/modules/modelgroups"
	"github.com/cezarychodun/freellms/internal/modules/models"
	"github.com/cezarychodun/freellms/internal/modules/ratelimits"
	"github.com/cezarychodun/freellms/internal/modules/usage"
	"github.com/cezarychodun/freellms/internal/proxy"
	"github.com/gorilla/mux"
	"github.com/jmoiron/sqlx"
)

type App struct {
	Router *mux.Router
	DB     *sqlx.DB
}

func (a *App) Initialize(config *config.Config) {
	db, err := database.Open(config.DB)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}

	modelRepo := models.NewModelRepository(db)
	rateLimitRepo := ratelimits.NewRateLimitRepository(db)
	usageRepo := usage.NewModelResourcesRepository(db)
	modelGroupRepo := modelgroups.NewModelGroupRepository(db)

	if err := ratelimits.LoadConfig(modelRepo, rateLimitRepo, modelGroupRepo, "config.yml", "defaults"); err != nil {
		log.Fatalf("failed to load rate limits config: %v", err)
	}

	selector := proxy.NewModelSelector(modelRepo, rateLimitRepo, usageRepo, modelGroupRepo)

	a.DB = db
	a.Router = apphttp.NewRouter(usageRepo, selector, modelGroupRepo, db)
	fmt.Println("App initialized successfully")
}

func (a *App) Run(host string) error {
	defer func() { _ = a.DB.Close() }()

	server := &nethttp.Server{
		Addr:              host,
		Handler:           a.Router,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serveErr:
		if errors.Is(err, nethttp.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutting down server: %w", err)
		}
		return nil
	}
}
