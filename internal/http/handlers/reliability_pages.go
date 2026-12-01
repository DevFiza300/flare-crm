package handlers

import (
	"net/http"
	"strconv"
	"time"
)

func (s *Server) Topology(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	services, err := s.reliab.ListServices(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	mons, _ := s.monitors.List(r.Context(), org.ID)
	var blast interface{}
	if sid := r.URL.Query().Get("blast"); sid != "" {
		id, _ := strconv.ParseInt(sid, 10, 64)
		if b, err := s.reliab.BlastRadius(r.Context(), org.ID, id); err == nil {
			blast = b
		}
	}
	s.render.Render(w, r, "pages/topology.html", PageData{
		Title: "Dependency map", Org: org, Orgs: orgs,
		Data: map[string]interface{}{
			"Services": services,
			"Monitors": mons,
			"Blast":    blast,
		},
	})
}

func (s *Server) TopologyCreateService(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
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
	_, _ = s.reliab.CreateService(r.Context(), org.ID, r.FormValue("name"), r.FormValue("tier"), mid)
	http.Redirect(w, r, "/app/"+org.Slug+"/topology", http.StatusSeeOther)
}

func (s *Server) TopologyAddDep(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	fromID, _ := strconv.ParseInt(r.FormValue("from_id"), 10, 64)
	toID, _ := strconv.ParseInt(r.FormValue("to_id"), 10, 64)
	_ = s.reliab.AddDependency(r.Context(), org.ID, fromID, toID)
	http.Redirect(w, r, "/app/"+org.Slug+"/topology", http.StatusSeeOther)
}

func (s *Server) SLOsPage(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	slos, err := s.reliab.ListSLOs(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	mons, _ := s.monitors.List(r.Context(), org.ID)
	s.render.Render(w, r, "pages/slos.html", PageData{
		Title: "SLOs & error budgets", Org: org, Orgs: orgs,
		Data: map[string]interface{}{"SLOs": slos, "Monitors": mons},
	})
}

func (s *Server) SLOCreate(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	mid, _ := strconv.ParseInt(r.FormValue("monitor_id"), 10, 64)
	target, _ := strconv.ParseFloat(r.FormValue("target_percent"), 64)
	window, _ := strconv.Atoi(r.FormValue("window_days"))
	_, _ = s.reliab.CreateSLO(r.Context(), org.ID, r.FormValue("name"), mid, target, window)
	http.Redirect(w, r, "/app/"+org.Slug+"/slos", http.StatusSeeOther)
}

func (s *Server) MaintenancePage(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	items, err := s.reliab.ListMaintenance(r.Context(), org.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.render.Render(w, r, "pages/maintenance.html", PageData{
		Title: "Maintenance windows", Org: org, Orgs: orgs, Data: items,
	})
}

func (s *Server) MaintenanceCreate(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	starts, err1 := time.ParseInLocation("2006-01-02T15:04", r.FormValue("starts_at"), time.Local)
	ends, err2 := time.ParseInLocation("2006-01-02T15:04", r.FormValue("ends_at"), time.Local)
	if err1 != nil || err2 != nil {
		http.Redirect(w, r, "/app/"+org.Slug+"/maintenance", http.StatusSeeOther)
		return
	}
	_, _ = s.reliab.CreateMaintenance(r.Context(), org.ID, r.FormValue("title"), starts, ends)
	http.Redirect(w, r, "/app/"+org.Slug+"/maintenance", http.StatusSeeOther)
}

func (s *Server) SettingsPage(w http.ResponseWriter, r *http.Request) {
	org, orgs, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	channels, _ := s.reliab.ListAlertChannels(r.Context(), org.ID)
	keys, _ := s.reliab.ListAPIKeys(r.Context(), org.ID)
	audit, _ := s.reliab.ListAudit(r.Context(), org.ID)
	s.render.Render(w, r, "pages/settings.html", PageData{
		Title: "Workspace settings", Org: org, Orgs: orgs,
		Data: map[string]interface{}{
			"Channels": channels,
			"APIKeys":  keys,
			"Audit":    audit,
			"NewKey":   r.URL.Query().Get("new_key"),
		},
	})
}

func (s *Server) AlertChannelCreate(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = s.reliab.CreateAlertChannel(r.Context(), org.ID, r.FormValue("name"), r.FormValue("target_url"))
	http.Redirect(w, r, "/app/"+org.Slug+"/settings", http.StatusSeeOther)
}

func (s *Server) APIKeyCreate(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.resolveOrg(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	_, raw, err := s.reliab.CreateAPIKey(r.Context(), org.ID, r.FormValue("name"))
	if err != nil {
		http.Redirect(w, r, "/app/"+org.Slug+"/settings", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/app/"+org.Slug+"/settings?new_key="+raw, http.StatusSeeOther)
}
