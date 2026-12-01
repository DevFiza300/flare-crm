package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/robinov/flare/internal/domain"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) apiOrgFromKey(r *http.Request) (*domain.APIKey, bool) {
	auth := r.Header.Get("Authorization")
	raw := ""
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		raw = strings.TrimSpace(auth[7:])
	}
	if raw == "" {
		raw = r.Header.Get("X-Flare-Key")
	}
	key, err := s.reliab.ResolveAPIKey(r.Context(), raw)
	if err != nil {
		return nil, false
	}
	return key, true
}

func (s *Server) APIOverview(w http.ResponseWriter, r *http.Request) {
	key, ok := s.apiOrgFromKey(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid api key"})
		return
	}
	stats, err := s.monitors.Stats(r.Context(), key.OrganizationID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if n, err := s.reliab.CountSLOsAtRisk(r.Context(), key.OrganizationID); err == nil {
		stats.SLOsAtRisk = n
	}
	mons, _ := s.monitors.List(r.Context(), key.OrganizationID)
	incs, _ := s.incidents.List(r.Context(), key.OrganizationID, true)
	slos, _ := s.reliab.ListSLOs(r.Context(), key.OrganizationID)

	type monDTO struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
		URL    string `json:"url,omitempty"`
	}
	mdtos := make([]monDTO, 0, len(mons))
	for _, m := range mons {
		mdtos = append(mdtos, monDTO{ID: m.ID, Name: m.Name, Kind: string(m.Kind), Status: string(m.Status), URL: m.URL})
	}
	type incDTO struct {
		ID     int64  `json:"id"`
		Title  string `json:"title"`
		Status string `json:"status"`
		Impact string `json:"impact"`
	}
	idtos := make([]incDTO, 0, len(incs))
	for _, i := range incs {
		idtos = append(idtos, incDTO{ID: i.ID, Title: i.Title, Status: string(i.Status), Impact: string(i.Impact)})
	}
	type sloDTO struct {
		Name            string  `json:"name"`
		Target          float64 `json:"target_percent"`
		Current         float64 `json:"current_uptime"`
		BudgetRemaining float64 `json:"budget_remaining"`
		Burning         bool    `json:"burning"`
	}
	sdtos := make([]sloDTO, 0, len(slos))
	for _, s := range slos {
		sdtos = append(sdtos, sloDTO{
			Name: s.Name, Target: s.TargetPercent, Current: s.CurrentUptime,
			BudgetRemaining: s.BudgetRemaining, Burning: s.Burning,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"stats":           stats,
		"monitors":        mdtos,
		"open_incidents":  idtos,
		"slos":            sdtos,
		"api_key_prefix":  key.Prefix,
	})
}
