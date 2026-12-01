package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

type MonitorService struct {
	store *store.Store
}

func NewMonitorService(s *store.Store) *MonitorService {
	return &MonitorService{store: s}
}

type CreateMonitorInput struct {
	Name           string
	Kind           domain.MonitorKind
	URL            string
	Method         string
	ExpectedStatus int
	IntervalSec    int
	TimeoutSec     int
	GraceSec       int
}

func (m *MonitorService) Create(ctx context.Context, orgID int64, in CreateMonitorInput) (*domain.Monitor, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Kind == "" {
		in.Kind = domain.MonitorKindHTTP
	}
	if in.Name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrValidation)
	}

	mon := &domain.Monitor{
		OrganizationID: orgID,
		Name:           in.Name,
		Kind:           in.Kind,
		Status:         domain.MonitorStatusPending,
		IntervalSec:    in.IntervalSec,
		TimeoutSec:     in.TimeoutSec,
		GraceSec:       in.GraceSec,
		Method:         "GET",
		ExpectedStatus: 200,
	}

	switch in.Kind {
	case domain.MonitorKindHeartbeat:
		if mon.IntervalSec < 30 {
			mon.IntervalSec = 60
		}
		if mon.GraceSec < mon.IntervalSec {
			mon.GraceSec = mon.IntervalSec * 2
		}
		tok, err := randomHex(16)
		if err != nil {
			return nil, err
		}
		mon.HeartbeatToken = tok
		mon.URL = ""
	default:
		u, err := url.ParseRequestURI(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("%w: url must be http or https", ErrValidation)
		}
		if in.Method == "" {
			in.Method = "GET"
		}
		switch in.Method {
		case "GET", "HEAD", "POST":
		default:
			return nil, fmt.Errorf("%w: unsupported method", ErrValidation)
		}
		if in.ExpectedStatus == 0 {
			in.ExpectedStatus = 200
		}
		if mon.IntervalSec < 15 {
			mon.IntervalSec = 60
		}
		if mon.TimeoutSec < 1 || mon.TimeoutSec > 60 {
			mon.TimeoutSec = 10
		}
		mon.URL = in.URL
		mon.Method = in.Method
		mon.ExpectedStatus = in.ExpectedStatus
	}

	created, err := m.store.CreateMonitor(ctx, mon)
	if err != nil {
		return nil, err
	}
	_ = m.store.AddAudit(ctx, &domain.AuditEntry{
		OrganizationID: orgID,
		Actor:          "user",
		Action:         "monitor.created",
		Target:         created.Name,
		Detail:         string(created.Kind),
	})
	return created, nil
}

func (m *MonitorService) List(ctx context.Context, orgID int64) ([]domain.Monitor, error) {
	return m.store.ListMonitors(ctx, orgID)
}

func (m *MonitorService) Get(ctx context.Context, orgID, id int64) (*domain.Monitor, error) {
	mon, err := m.store.GetMonitor(ctx, id)
	if err != nil {
		return nil, err
	}
	if mon.OrganizationID != orgID {
		return nil, ErrForbidden
	}
	return mon, nil
}

func (m *MonitorService) Delete(ctx context.Context, orgID, id int64) error {
	return m.store.DeleteMonitor(ctx, orgID, id)
}

func (m *MonitorService) SetPaused(ctx context.Context, orgID, id int64, paused bool) error {
	return m.store.SetMonitorPaused(ctx, orgID, id, paused)
}

func (m *MonitorService) RecentChecks(ctx context.Context, orgID, id int64, limit int) ([]domain.CheckResult, error) {
	if _, err := m.Get(ctx, orgID, id); err != nil {
		return nil, err
	}
	return m.store.ListRecentChecks(ctx, id, limit)
}

func (m *MonitorService) Stats(ctx context.Context, orgID int64) (*domain.DashboardStats, error) {
	return m.store.DashboardStats(ctx, orgID)
}

func (m *MonitorService) Uptime(ctx context.Context, monitorID int64, days int) (float64, error) {
	return m.store.UptimePercent(ctx, monitorID, days)
}

func (m *MonitorService) IngestHeartbeat(ctx context.Context, token string) (*domain.Monitor, error) {
	mon, err := m.store.GetMonitorByHeartbeatToken(ctx, token)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	prev := mon.Status
	if err := m.store.TouchHeartbeat(ctx, mon.ID, now); err != nil {
		return nil, err
	}
	_ = m.store.InsertCheckResult(ctx, &domain.CheckResult{
		MonitorID:  mon.ID,
		Success:    true,
		StatusCode: 200,
		LatencyMs:  0,
		CheckedAt:  now,
	})
	if prev == domain.MonitorStatusDown {
		if existing, err := m.store.FindOpenIncidentForMonitor(ctx, mon.OrganizationID, mon.ID); err == nil {
			_ = m.store.AddIncidentUpdate(ctx, existing.ID, domain.IncidentResolved,
				"Heartbeat resumed — worker/cron is phoning home again.")
		}
	}
	mon.Status = domain.MonitorStatusUp
	mon.LastCheckedAt = &now
	return mon, nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
