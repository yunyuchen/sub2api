package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	analytics "spool-analytics"
	"spool-analytics/internal/auth"
	"spool-analytics/internal/cache"
	"spool-analytics/internal/config"
	"spool-analytics/internal/server"
	"spool-analytics/internal/service"
	"spool-analytics/internal/store"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var repo store.Repository
	modeLabel := "postgres-readonly"
	if cfg.DemoMode {
		repo = store.NewDemoRepository(cfg.Location, time.Now)
		modeLabel = "demo"
	} else {
		pgRepo, err := store.NewPostgresRepository(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("database init error: %v", err)
		}
		repo = pgRepo
	}
	defer func() {
		if err := repo.Close(); err != nil {
			log.Printf("close repository: %v", err)
		}
	}()

	webFS, err := analytics.WebDistFS()
	if err != nil {
		log.Fatalf("embed web dist error: %v", err)
	}

	c := cache.New(10 * time.Second)
	authMgr := auth.NewManager(cfg.AdminPassword, cfg.AdminAPIToken, cfg.SessionSecret, cfg.CookieSecure, cfg.NoAuth)
	svc := service.NewAnalyticsService(repo, c, cfg.Location, time.Now)
	srv := server.New(svc, repo, authMgr, webFS)

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("spool-analytics listening on %s (mode=%s, tz=%s, no_auth=%v)",
			cfg.ListenAddr, modeLabel, cfg.Timezone, cfg.NoAuth)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down spool-analytics...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
