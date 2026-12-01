package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/events"
	"github.com/robinov/flare/internal/store"
)

type Checker struct {
	store    *store.Store
	hub      *events.Hub
	interval time.Duration
	client   *http.Client
	log      *slog.Logger
}

func NewChecker(s *store.Store, hub *events.Hub, interval, timeout time.Duration, log *slog.Logger) *Checker {
	return &Checker{
		store:    s,
		hub:      hub,
		interval: interval,
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			},
		},
		log: log,
	}
}

func (c *Checker) Run(ctx context.Context) {
	c.log.Info("monitor worker started", "interval", c.interval)
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	c.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			c.log.Info("monitor worker stopped")
			return
		case <-ticker.C:
			c.tick(ctx)
		}
	}
}

func (c *Checker) tick(ctx context.Context) {
	monitors, err := c.store.ListDueMonitors(ctx, time.Now().UTC())
	if err != nil {
		c.log.Error("list due monitors", "err", err)
		return
	}
	for _, m := range monitors {
		if m.Kind == domain.MonitorKindHeartbeat {
			c.missedHeartbeat(ctx, m)
			continue
		}
		c.checkHTTP(ctx, m)
	}
}

func (c *Checker) checkHTTP(ctx context.Context, m domain.Monitor) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, m.Method, m.URL, nil)
	if err != nil {
		c.record(ctx, m, false, 0, time.Since(start), err.Error())
		return
	}
	req.Header.Set("User-Agent", "FlareMonitor/1.0 (+https://flare.dev)")

	resp, err := c.client.Do(req)
	latency := time.Since(start)
	if err != nil {
		c.record(ctx, m, false, 0, latency, err.Error())
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))

	ok := resp.StatusCode == m.ExpectedStatus
	errMsg := ""
	if !ok {
		errMsg = fmt.Sprintf("expected status %d, got %d", m.ExpectedStatus, resp.StatusCode)
	}
	c.record(ctx, m, ok, resp.StatusCode, latency, errMsg)
}

func (c *Checker) missedHeartbeat(ctx context.Context, m domain.Monitor) {
	if m.Status == domain.MonitorStatusDown {
		return
	}
	c.record(ctx, m, false, 0, 0, "heartbeat missed — no ping within grace window")
}

func (c *Checker) record(ctx context.Context, m domain.Monitor, success bool, statusCode int, latency time.Duration, errMsg string) {
	now := time.Now().UTC()
	ms := latency.Milliseconds()
	status := domain.MonitorStatusUp
	if !success {
		status = domain.MonitorStatusDown
	}

	inMaint, _ := c.store.IsInMaintenance(ctx, m.OrganizationID, now)

	result := &domain.CheckResult{
		MonitorID:  m.ID,
		Success:    success,
		StatusCode: statusCode,
		LatencyMs:  ms,
		Error:      errMsg,
		CheckedAt:  now,
	}
	if err := c.store.InsertCheckResult(ctx, result); err != nil {
		c.log.Error("insert check result", "monitor", m.ID, "err", err)
	}
	if err := c.store.UpdateMonitorStatus(ctx, m.ID, status, ms, now); err != nil {
		c.log.Error("update monitor status", "monitor", m.ID, "err", err)
	}

	c.publish(domain.LiveEvent{
		OrganizationID: m.OrganizationID,
		Type:           "check",
		Title:          m.Name,
		Detail:         fmt.Sprintf("%s · %dms", status, ms),
		Severity:       map[bool]string{true: "info", false: "critical"}[success],
		At:             now,
	})

	prev := m.Status
	if !success && prev != domain.MonitorStatusDown {
		if inMaint {
			c.log.Info("failure during maintenance — suppressing incident", "monitor", m.Name)
			return
		}
		c.openIncident(ctx, m, errMsg)
	}
	if success && prev == domain.MonitorStatusDown {
		c.resolveIncident(ctx, m)
	}
}

func (c *Checker) openIncident(ctx context.Context, m domain.Monitor, detail string) {
	existing, err := c.store.FindOpenIncidentForMonitor(ctx, m.OrganizationID, m.ID)
	if err == nil && existing != nil {
		return
	}
	msg := "Automated alert: monitor is failing health checks."
	if m.Kind == domain.MonitorKindHeartbeat {
		msg = "Automated alert: heartbeat missed. Cron/worker did not check in."
	}
	if detail != "" {
		msg = msg + " " + detail
	}
	mid := m.ID
	inc, err := c.store.CreateIncident(ctx, &domain.Incident{
		OrganizationID: m.OrganizationID,
		MonitorID:      &mid,
		Title:          fmt.Sprintf("%s is down", m.Name),
		Status:         domain.IncidentInvestigating,
		Impact:         domain.ImpactMajor,
	}, msg)
	if err != nil {
		c.log.Error("auto-create incident", "monitor", m.ID, "err", err)
		return
	}
	_ = c.store.AddAudit(ctx, &domain.AuditEntry{
		OrganizationID: m.OrganizationID,
		Actor:          "system",
		Action:         "incident.auto_opened",
		Target:         m.Name,
		Detail:         detail,
	})
	c.publish(domain.LiveEvent{
		OrganizationID: m.OrganizationID,
		Type:           "incident",
		Title:          "Incident opened",
		Detail:         m.Name + " is down",
		Severity:       "critical",
		At:             time.Now().UTC(),
	})
	c.dispatchWebhooks(ctx, m.OrganizationID, map[string]any{
		"event":    "incident.opened",
		"monitor":  m.Name,
		"incident": inc.Title,
		"message":  msg,
	})
	c.log.Warn("monitor down — incident opened", "monitor", m.Name, "kind", m.Kind)
}

func (c *Checker) resolveIncident(ctx context.Context, m domain.Monitor) {
	existing, err := c.store.FindOpenIncidentForMonitor(ctx, m.OrganizationID, m.ID)
	if err != nil {
		return
	}
	if err := c.store.AddIncidentUpdate(ctx, existing.ID, domain.IncidentResolved,
		"Automated update: monitor recovered and is responding normally."); err != nil {
		c.log.Error("auto-resolve incident", "incident", existing.ID, "err", err)
		return
	}
	c.publish(domain.LiveEvent{
		OrganizationID: m.OrganizationID,
		Type:           "incident",
		Title:          "Incident resolved",
		Detail:         m.Name + " recovered",
		Severity:       "info",
		At:             time.Now().UTC(),
	})
	c.dispatchWebhooks(ctx, m.OrganizationID, map[string]any{
		"event":   "incident.resolved",
		"monitor": m.Name,
	})
	c.log.Info("monitor recovered — incident resolved", "monitor", m.Name)
}

func (c *Checker) publish(ev domain.LiveEvent) {
	if c.hub != nil {
		c.hub.Publish(ev)
	}
}

func (c *Checker) dispatchWebhooks(ctx context.Context, orgID int64, payload map[string]any) {
	channels, err := c.store.ListEnabledAlertChannels(ctx, orgID)
	if err != nil || len(channels) == 0 {
		return
	}
	body, _ := json.Marshal(payload)
	for _, ch := range channels {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ch.TargetURL, bytes.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "FlareAlerts/1.0")
		resp, err := c.client.Do(req)
		if err != nil {
			c.log.Warn("webhook failed", "channel", ch.Name, "err", err)
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
	}
}
