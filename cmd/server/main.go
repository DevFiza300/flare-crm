package main

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/robinov/flare/internal/config"
	"github.com/robinov/flare/internal/events"
	httpx "github.com/robinov/flare/internal/http"
	"github.com/robinov/flare/internal/http/handlers"
	"github.com/robinov/flare/internal/seed"
	"github.com/robinov/flare/internal/service"
	"github.com/robinov/flare/internal/store"
	"github.com/robinov/flare/internal/worker"
	"github.com/robinov/flare/web"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if cfg.SeedOnStart {
		if err := seed.Run(ctx, st, log); err != nil {
			log.Error("seed", "err", err)
			os.Exit(1)
		}
	}

	tmplFS, err := fs.Sub(web.TemplateFS, "templates")
	if err != nil {
		log.Error("templates fs", "err", err)
		os.Exit(1)
	}
	staticFS, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		log.Error("static fs", "err", err)
		os.Exit(1)
	}

	render, err := handlers.NewRenderer(tmplFS, cfg.AppName)
	if err != nil {
		log.Error("templates", "err", err)
		os.Exit(1)
	}

	hub := events.NewHub()
	auth := service.NewAuthService(st)
	orgs := service.NewOrgService(st)
	monitors := service.NewMonitorService(st)
	incidents := service.NewIncidentService(st)
	pages := service.NewStatusPageService(st)
	reliab := service.NewReliabilityService(st)

	checker := worker.NewChecker(st, hub, cfg.CheckInterval, cfg.RequestTimeout, log)
	go checker.Run(ctx)

	router := httpx.NewRouter(cfg, log, render, hub, auth, orgs, monitors, incidents, pages, reliab, staticFS)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// WriteTimeout left unset so SSE live feeds can stay open.
		IdleTimeout: 90 * time.Second,
	}

	go func() {
		log.Info("flare listening", "addr", cfg.Addr, "url", cfg.AppURL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server", "err", err)
			cancel()
		}
	}()

	<-ctx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("flare stopped")
}
