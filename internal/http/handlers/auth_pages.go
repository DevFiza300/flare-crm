package handlers

import (
	"net/http"

	"github.com/robinov/flare/internal/http/middleware"
	"github.com/robinov/flare/internal/service"
)

func (s *Server) Home(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r.Context()) != nil {
		http.Redirect(w, r, "/app", http.StatusSeeOther)
		return
	}
	s.render.Render(w, r, "pages/landing.html", PageData{
		Title: "Reliability command center for SaaS teams",
	})
}

func (s *Server) LoginForm(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r.Context()) != nil {
		http.Redirect(w, r, "/app", http.StatusSeeOther)
		return
	}
	s.render.Render(w, r, "pages/login.html", PageData{Title: "Sign in"})
}

func (s *Server) LoginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.render.Render(w, r, "pages/login.html", PageData{Title: "Sign in", Error: "Invalid form"})
		return
	}
	_, token, err := s.auth.Login(r.Context(), r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		s.render.Render(w, r, "pages/login.html", PageData{Title: "Sign in", Error: "Invalid email or password"})
		return
	}
	s.setSession(w, token)
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}

func (s *Server) RegisterForm(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r.Context()) != nil {
		http.Redirect(w, r, "/app", http.StatusSeeOther)
		return
	}
	s.render.Render(w, r, "pages/register.html", PageData{Title: "Create account"})
}

func (s *Server) RegisterSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.render.Render(w, r, "pages/register.html", PageData{Title: "Create account", Error: "Invalid form"})
		return
	}
	_, _, token, err := s.auth.Register(r.Context(), service.RegisterInput{
		Name:     r.FormValue("name"),
		Email:    r.FormValue("email"),
		Password: r.FormValue("password"),
		OrgName:  r.FormValue("org_name"),
	})
	if err != nil {
		s.render.Render(w, r, "pages/register.html", PageData{Title: "Create account", Error: err.Error()})
		return
	}
	s.setSession(w, token)
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}

func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	if tok := middleware.SessionFrom(r.Context()); tok != "" {
		_ = s.auth.Logout(r.Context(), tok)
	}
	s.clearSession(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
