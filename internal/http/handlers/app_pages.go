package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/http/middleware"
	"github.com/robinov/flare/internal/service"
)

func (s *Server) AppIndex(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFrom(r.Context())
	orgs, err := s.orgs.ListForUser(r.Context(), user.UserID)
	if err != nil || len(orgs) == 0 {
		http.Error(w, "no workspace", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/app/"+orgs[0].Slug, http.StatusSeeOther)
}

func (s *Server) Dashboard(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	stats, err := s.monitors.Stats(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if n, err := s.reliab.CountSLOsAtRisk(r.Context(), org.ID); err == nil {
		stats.SLOsAtRisk = n
	}
	mons, _ := s.monitors.List(r.Context(), org.ID)
	incs, _ := s.incidents.List(r.Context(), org.ID, true)
	slos, _ := s.reliab.ListSLOs(r.Context(), org.ID)
	services, _ := s.reliab.ListServices(r.Context(), org.ID)
	s.render.Render(w, r, "pages/dashboard.html", PageData{
		Title: "Command center",
		Org:   org,
		Orgs:  orgs,
		Data: map[string]interface{}{
			"Stats":     stats,
			"Monitors":  mons,
			"Incidents": incs,
			"SLOs":      slos,
			"Services":  services,
		},
	})
}

func (s *Server) MonitorsList(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	mons, err := s.monitors.List(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	type row struct {
		Monitor domain.Monitor
		Uptime  float64
	}
	rows := make([]row, 0, len(mons))
	for _, m := range mons {
		up, _ := s.monitors.Uptime(r.Context(), m.ID, 30)
		rows = append(rows, row{Monitor: m, Uptime: up})
	}
	s.render.Render(w, r, "pages/monitors.html", PageData{
		Title: "Monitors", Org: org, Orgs: orgs, Data: rows,
	})
}

func (s *Server) MonitorNewForm(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	s.render.Render(w, r, "pages/monitor_new.html", PageData{Title: "New monitor", Org: org, Orgs: orgs})
}

func (s *Server) MonitorCreate(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	expected, _ := strconv.Atoi(r.FormValue("expected_status"))
	interval, _ := strconv.Atoi(r.FormValue("interval_sec"))
	timeout, _ := strconv.Atoi(r.FormValue("timeout_sec"))
	grace, _ := strconv.Atoi(r.FormValue("grace_sec"))
	kind := domain.MonitorKind(r.FormValue("kind"))
	mon, err := s.monitors.Create(r.Context(), org.ID, service.CreateMonitorInput{
		Name:           r.FormValue("name"),
		Kind:           kind,
		URL:            r.FormValue("url"),
		Method:         r.FormValue("method"),
		ExpectedStatus: expected,
		IntervalSec:    interval,
		TimeoutSec:     timeout,
		GraceSec:       grace,
	})
	if err != nil {
		s.render.Render(w, r, "pages/monitor_new.html", PageData{
			Title: "New monitor", Org: org, Orgs: orgs, Error: err.Error(),
		})
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/app/%s/monitors/%d", org.Slug, mon.ID), http.StatusSeeOther)
}

func (s *Server) MonitorDetail(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	mon, err := s.monitors.Get(r.Context(), org.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	checks, _ := s.monitors.RecentChecks(r.Context(), org.ID, id, 40)
	uptime, _ := s.monitors.Uptime(r.Context(), id, 30)
	s.render.Render(w, r, "pages/monitor_detail.html", PageData{
		Title: mon.Name, Org: org, Orgs: orgs,
		Data: map[string]interface{}{
			"Monitor": mon,
			"Checks":  checks,
			"Uptime":  uptime,
			"AppURL":  s.cfg.AppURL,
		},
	})
}

func (s *Server) MonitorDelete(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.monitors.Delete(r.Context(), org.ID, id)
	http.Redirect(w, r, "/app/"+org.Slug+"/monitors", http.StatusSeeOther)
}

func (s *Server) MonitorPause(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	paused := r.FormValue("paused") == "1"
	_ = s.monitors.SetPaused(r.Context(), org.ID, id, paused)
	http.Redirect(w, r, "/app/"+org.Slug+"/monitors/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) IncidentsList(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	incs, err := s.incidents.List(r.Context(), org.ID, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.render.Render(w, r, "pages/incidents.html", PageData{
		Title: "Incidents", Org: org, Orgs: orgs, Data: incs,
	})
}

func (s *Server) IncidentNewForm(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	mons, _ := s.monitors.List(r.Context(), org.ID)
	s.render.Render(w, r, "pages/incident_new.html", PageData{
		Title: "Report incident", Org: org, Orgs: orgs, Data: mons,
	})
}

func (s *Server) IncidentCreate(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	var mid *int64
	if v := r.FormValue("monitor_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			mid = &id
		}
	}
	inc, err := s.incidents.Create(r.Context(), org.ID, service.CreateIncidentInput{
		Title:     r.FormValue("title"),
		Impact:    domain.IncidentImpact(r.FormValue("impact")),
		Message:   r.FormValue("message"),
		MonitorID: mid,
	})
	if err != nil {
		mons, _ := s.monitors.List(r.Context(), org.ID)
		s.render.Render(w, r, "pages/incident_new.html", PageData{
			Title: "Report incident", Org: org, Orgs: orgs, Error: err.Error(), Data: mons,
		})
		return
	}
	http.Redirect(w, r, "/app/"+org.Slug+"/incidents/"+strconv.FormatInt(inc.ID, 10), http.StatusSeeOther)
}

func (s *Server) IncidentDetail(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	inc, err := s.incidents.Get(r.Context(), org.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render.Render(w, r, "pages/incident_detail.html", PageData{
		Title: inc.Title, Org: org, Orgs: orgs, Data: inc,
	})
}

func (s *Server) IncidentUpdate(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = r.ParseForm()
	_ = s.incidents.AddUpdate(r.Context(), org.ID, id,
		domain.IncidentStatus(r.FormValue("status")),
		r.FormValue("message"),
	)
	http.Redirect(w, r, "/app/"+org.Slug+"/incidents/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) StatusPagesList(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	pages, err := s.pages.List(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.render.Render(w, r, "pages/status_pages.html", PageData{
		Title: "Status pages", Org: org, Orgs: orgs, Data: pages,
	})
}

func (s *Server) StatusPageNewForm(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	mons, _ := s.monitors.List(r.Context(), org.ID)
	s.render.Render(w, r, "pages/status_page_new.html", PageData{
		Title: "New status page", Org: org, Orgs: orgs, Data: mons,
	})
}

func (s *Server) StatusPageCreate(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	var ids []int64
	for _, v := range r.Form["monitor_ids"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			ids = append(ids, id)
		}
	}
	sp, err := s.pages.Create(r.Context(), org.ID, service.CreateStatusPageInput{
		Name:       r.FormValue("name"),
		Slug:       r.FormValue("slug"),
		Headline:   r.FormValue("headline"),
		MonitorIDs: ids,
	})
	if err != nil {
		mons, _ := s.monitors.List(r.Context(), org.ID)
		s.render.Render(w, r, "pages/status_page_new.html", PageData{
			Title: "New status page", Org: org, Orgs: orgs, Error: err.Error(), Data: mons,
		})
		return
	}
	http.Redirect(w, r, "/status/"+sp.Slug, http.StatusSeeOther)
}

func (s *Server) PublicStatus(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	sp, components, incidents, err := s.pages.PublicView(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	overall := "operational"
	for _, c := range components {
		if c.Monitor != nil && c.Monitor.Status == domain.MonitorStatusDown {
			overall = "major_outage"
			break
		}
		if c.Monitor != nil && c.Monitor.Status == domain.MonitorStatusPending {
			overall = "degraded"
		}
	}
	for _, inc := range incidents {
		if inc.Status != domain.IncidentResolved && overall == "operational" {
			overall = "degraded"
		}
	}
	s.render.Render(w, r, "pages/public_status.html", PageData{
		Title: sp.Name,
		Data: map[string]interface{}{
			"Page":       sp,
			"Components": components,
			"Incidents":  incidents,
			"Overall":    overall,
		},
	})
}

func (s *Server) LiveEvents(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := s.hub.Subscribe(org.ID)
	defer s.hub.Unsubscribe(org.ID, ch)

	bootstrap, _ := json.Marshal(domain.LiveEvent{
		OrganizationID: org.ID,
		Type:           "system",
		Title:          "Live feed connected",
		Detail:         "Streaming monitor + incident events",
		Severity:       "info",
		At:             time.Now().UTC(),
	})
	fmt.Fprintf(w, "data: %s\n\n", bootstrap)
	flusher.Flush()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

func (s *Server) HeartbeatIngest(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	mon, err := s.monitors.IngestHeartbeat(r.Context(), token)
	if err != nil {
		http.Error(w, "unknown heartbeat token", http.StatusNotFound)
		return
	}
	s.hub.Publish(domain.LiveEvent{
		OrganizationID: mon.OrganizationID,
		Type:           "heartbeat",
		Title:          mon.Name,
		Detail:         "Heartbeat received",
		Severity:       "info",
		At:             time.Now().UTC(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "monitor": mon.Name, "status": mon.Status})
}
