package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"civ-server/internal/auth"
	"civ-server/internal/config"
	"civ-server/internal/db"
	"civ-server/internal/eventbus"
	"civ-server/internal/httpapi"
	"civ-server/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connect failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		logger.Error("database migration failed", "err", err)
		os.Exit(1)
	}
	if err := service.EnsureFrontierFlagsPopulated(ctx, pool); err != nil {
		logger.Error("frontier flag backfill failed", "err", err)
		os.Exit(1)
	}
	if err := service.EnsureFindingSpriteKeys(ctx, pool); err != nil {
		logger.Error("finding sprite key backfill failed", "err", err)
		os.Exit(1)
	}
	if err := service.EnsureWanderingSpawns(ctx, pool, time.Now().UTC()); err != nil {
		logger.Error("initial wandering spawns failed", "err", err)
	}
	if err := service.EnsurePolderStorms(ctx, pool, time.Now().UTC()); err != nil {
		logger.Error("initial polder storms failed", "err", err)
	}
	logger.Info("database ready and migrations applied")

	bus := eventbus.NewInMemoryBus(logger)
	bus.Subscribe("*", func(_ context.Context, ev eventbus.Event) error {
		logger.Info("domain_event", "type", ev.Type, "parent_h3", ev.ParentH3, "payload", ev.Payload)
		return nil
	})

	economySvc := service.NewEconomyService(pool, cfg, bus)
	go economySvc.RunTicker(ctx, 5*time.Minute)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Pool:             pool,
		JWTSecret:        cfg.JWTSecret,
		SessionValidator: auth.NewPostgresSessionValidator(pool),
		APKFilePath:      cfg.APKFilePath,
		TilesDir:         cfg.TilesDir,
		SeasonTheme:      cfg.SeasonTheme,
		SeasonTilesDir:   cfg.SeasonTilesDir,
		Logger:           logger,
		AuthService:      service.NewAuthService(pool, cfg.JWTSecret),
		WorldService:     service.NewWorldService(pool, cfg, bus),
		FindingService:   service.NewFindingService(pool, cfg, bus),
		StructureService: service.NewStructureService(pool, cfg, bus),
		MarketService:    service.NewMarketService(pool, cfg, bus),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("api server listening", "port", cfg.Port, "dev_mode", cfg.DevMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down api server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown error", "err", err)
	}
}
