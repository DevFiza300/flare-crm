package httpx

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/robinov/flare/internal/config"
	"github.com/robinov/flare/internal/events"
	"github.com/robinov/flare/internal/http/handlers"
	"github.com/robinov/flare/internal/http/middleware"
	"github.com/robinov/flare/internal/service"
)

func NewRouter(
	cfg config.Config,
	log *slog.Logger,
	render *handlers.Renderer,
	hub *events.Hub,
	auth *service.AuthService,
	orgs *service.OrgService,
	monitors *service.MonitorService,
	incidents *service.IncidentService,
	pages *service.StatusPageService,
	reliab *service.ReliabilityService,
	staticFS fs.FS,
) http.Handler {
	s := handlers.NewServer(cfg, render, hub, auth, orgs, monitors, incidents, pages, reliab)
	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	mux.HandleFunc("GET /{$}", s.Home)
	mux.HandleFunc("GET /login", s.LoginForm)
	mux.HandleFunc("POST /login", s.LoginSubmit)
	mux.HandleFunc("GET /register", s.RegisterForm)
	mux.HandleFunc("POST /register", s.RegisterSubmit)
	mux.HandleFunc("POST /logout", s.Logout)
	mux.HandleFunc("GET /status/{slug}", s.PublicStatus)
	mux.HandleFunc("POST /heartbeat/{token}", s.HeartbeatIngest)
	mux.HandleFunc("GET /heartbeat/{token}", s.HeartbeatIngest)
	mux.HandleFunc("GET /api/v1/overview", s.APIOverview)

	authOnly := func(h http.HandlerFunc) http.Handler {
		return middleware.RequireAuth(h)
	}

	mux.Handle("GET /app", authOnly(s.AppIndex))
	mux.Handle("GET /app/{org}", authOnly(s.Dashboard))
	mux.Handle("GET /app/{org}/events", authOnly(s.LiveEvents))
	mux.Handle("GET /app/{org}/monitors", authOnly(s.MonitorsList))
	mux.Handle("GET /app/{org}/monitors/new", authOnly(s.MonitorNewForm))
	mux.Handle("POST /app/{org}/monitors", authOnly(s.MonitorCreate))
	mux.Handle("GET /app/{org}/monitors/{id}", authOnly(s.MonitorDetail))
	mux.Handle("POST /app/{org}/monitors/{id}/delete", authOnly(s.MonitorDelete))
	mux.Handle("POST /app/{org}/monitors/{id}/pause", authOnly(s.MonitorPause))
	mux.Handle("GET /app/{org}/incidents", authOnly(s.IncidentsList))
	mux.Handle("GET /app/{org}/incidents/new", authOnly(s.IncidentNewForm))
	mux.Handle("POST /app/{org}/incidents", authOnly(s.IncidentCreate))
	mux.Handle("GET /app/{org}/incidents/{id}", authOnly(s.IncidentDetail))
	mux.Handle("POST /app/{org}/incidents/{id}/updates", authOnly(s.IncidentUpdate))
	mux.Handle("GET /app/{org}/status-pages", authOnly(s.StatusPagesList))
	mux.Handle("GET /app/{org}/status-pages/new", authOnly(s.StatusPageNewForm))
	mux.Handle("POST /app/{org}/status-pages", authOnly(s.StatusPageCreate))
	mux.Handle("GET /app/{org}/topology", authOnly(s.Topology))
	mux.Handle("POST /app/{org}/topology/services", authOnly(s.TopologyCreateService))
	mux.Handle("POST /app/{org}/topology/deps", authOnly(s.TopologyAddDep))
	mux.Handle("GET /app/{org}/slos", authOnly(s.SLOsPage))
	mux.Handle("POST /app/{org}/slos", authOnly(s.SLOCreate))
	mux.Handle("GET /app/{org}/maintenance", authOnly(s.MaintenancePage))
	mux.Handle("POST /app/{org}/maintenance", authOnly(s.MaintenanceCreate))
	mux.Handle("GET /app/{org}/settings", authOnly(s.SettingsPage))
	mux.Handle("POST /app/{org}/settings/alerts", authOnly(s.AlertChannelCreate))
	mux.Handle("POST /app/{org}/settings/api-keys", authOnly(s.APIKeyCreate))

	return middleware.Chain(mux,
		middleware.SecureHeaders,
		middleware.RequestLogger(log),
		middleware.LoadSession(auth, handlers.SessionCookieName()),
	)
}
