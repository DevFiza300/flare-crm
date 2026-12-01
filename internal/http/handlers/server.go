package handlers

import (
	"net/http"
	"time"

	"github.com/robinov/flare/internal/config"
	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/events"
	"github.com/robinov/flare/internal/http/middleware"
	"github.com/robinov/flare/internal/service"
)

const sessionCookie = "flare_session"

type Server struct {
	cfg      config.Config
	render   *Renderer
	hub      *events.Hub
	auth     *service.AuthService
	orgs     *service.OrgService
	monitors *service.MonitorService
	incidents *service.IncidentService
	pages    *service.StatusPageService
	reliab   *service.ReliabilityService
}

func NewServer(
	cfg config.Config,
	render *Renderer,
	hub *events.Hub,
	auth *service.AuthService,
	orgs *service.OrgService,
	monitors *service.MonitorService,
	incidents *service.IncidentService,
	pages *service.StatusPageService,
	reliab *service.ReliabilityService,
) *Server {
	return &Server{
		cfg:       cfg,
		render:    render,
		hub:       hub,
		auth:      auth,
		orgs:      orgs,
		monitors:  monitors,
		incidents: incidents,
		pages:     pages,
		reliab:    reliab,
	}
}

func SessionCookieName() string { return sessionCookie }

func (s *Server) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.CookieSecure,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (s *Server) resolveOrg(w http.ResponseWriter, r *http.Request) (*domain.Organization, []domain.Organization, bool) {
	user := middleware.UserFrom(r.Context())
	orgs, err := s.orgs.ListForUser(r.Context(), user.UserID)
	if err != nil || len(orgs) == 0 {
		http.Error(w, "no workspace", http.StatusBadRequest)
		return nil, nil, false
	}
	slug := r.PathValue("org")
	if slug == "" {
		return &orgs[0], orgs, true
	}
	org, err := s.orgs.BySlug(r.Context(), user.UserID, slug)
	if err != nil {
		http.Error(w, "workspace not found", http.StatusNotFound)
		return nil, nil, false
	}
	return org, orgs, true
}
