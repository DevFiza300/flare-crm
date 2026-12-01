package seed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

func Run(ctx context.Context, s *store.Store, log *slog.Logger) error {
	_, err := s.GetUserByEmail(ctx, "demo@flare.dev")
	if err == nil {
		log.Info("seed skipped — demo user already exists")
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("demo12345"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user, err := s.CreateUser(ctx, "demo@flare.dev", "Robinov Demo", string(hash))
	if err != nil {
		return err
	}
	org, err := s.CreateOrganization(ctx, "Northwind Cloud", "northwind")
	if err != nil {
		return err
	}
	if err := s.AddMembership(ctx, org.ID, user.ID, domain.RoleOwner); err != nil {
		return err
	}

	monitors := []domain.Monitor{
		{
			OrganizationID: org.ID, Name: "Edge CDN", Kind: domain.MonitorKindHTTP,
			URL: "https://example.com", Method: "GET", ExpectedStatus: 200,
			IntervalSec: 60, TimeoutSec: 10, Status: domain.MonitorStatusUp,
		},
		{
			OrganizationID: org.ID, Name: "Checkout API", Kind: domain.MonitorKindHTTP,
			URL: "https://httpbin.org/status/200", Method: "GET", ExpectedStatus: 200,
			IntervalSec: 30, TimeoutSec: 10, Status: domain.MonitorStatusUp,
		},
		{
			OrganizationID: org.ID, Name: "Billing API", Kind: domain.MonitorKindHTTP,
			URL: "https://httpbin.org/delay/0", Method: "GET", ExpectedStatus: 200,
			IntervalSec: 45, TimeoutSec: 10, Status: domain.MonitorStatusUp,
		},
		{
			OrganizationID: org.ID, Name: "Payments canary", Kind: domain.MonitorKindHTTP,
			URL: "https://httpbin.org/status/500", Method: "GET", ExpectedStatus: 200,
			IntervalSec: 60, TimeoutSec: 8, Status: domain.MonitorStatusPending,
		},
		{
			OrganizationID: org.ID, Name: "Invoice cron", Kind: domain.MonitorKindHeartbeat,
			IntervalSec: 60, GraceSec: 90, HeartbeatToken: "demoheartbeat001122334455",
			Status: domain.MonitorStatusUp,
		},
	}

	var created []*domain.Monitor
	now := time.Now().UTC()
	for i, m := range monitors {
		cm, err := s.CreateMonitor(ctx, &m)
		if err != nil {
			return err
		}
		for j := 0; j < 24; j++ {
			checked := now.Add(-time.Duration(j) * time.Minute * 15)
			success := true
			code := 200
			latency := int64(80 + (i*17) + (j%5)*11)
			errMsg := ""
			if cm.Name == "Payments canary" && j%4 == 0 {
				success = false
				code = 500
				latency = 220
				errMsg = "expected status 200, got 500"
			}
			if err := s.InsertCheckResult(ctx, &domain.CheckResult{
				MonitorID: cm.ID, Success: success, StatusCode: code,
				LatencyMs: latency, Error: errMsg, CheckedAt: checked,
			}); err != nil {
				return err
			}
		}
		status := domain.MonitorStatusUp
		lat := int64(95 + i*12)
		if cm.Name == "Payments canary" {
			status = domain.MonitorStatusDown
			lat = 240
		}
		if err := s.UpdateMonitorStatus(ctx, cm.ID, status, lat, now.Add(-2*time.Minute)); err != nil {
			return err
		}
		created = append(created, cm)
	}

	// Topology: Edge -> Checkout API -> Billing API -> Payments canary
	//                        \-> Invoice cron
	edge, _ := s.CreateService(ctx, &domain.ServiceNode{OrganizationID: org.ID, Name: "Edge CDN", Tier: "edge", MonitorID: &created[0].ID})
	checkout, _ := s.CreateService(ctx, &domain.ServiceNode{OrganizationID: org.ID, Name: "Checkout API", Tier: "api", MonitorID: &created[1].ID})
	billing, _ := s.CreateService(ctx, &domain.ServiceNode{OrganizationID: org.ID, Name: "Billing API", Tier: "api", MonitorID: &created[2].ID})
	payments, _ := s.CreateService(ctx, &domain.ServiceNode{OrganizationID: org.ID, Name: "Payments canary", Tier: "data", MonitorID: &created[3].ID})
	cron, _ := s.CreateService(ctx, &domain.ServiceNode{OrganizationID: org.ID, Name: "Invoice cron", Tier: "worker", MonitorID: &created[4].ID})

	_ = s.AddServiceDep(ctx, org.ID, edge.ID, checkout.ID)
	_ = s.AddServiceDep(ctx, org.ID, checkout.ID, billing.ID)
	_ = s.AddServiceDep(ctx, org.ID, billing.ID, payments.ID)
	_ = s.AddServiceDep(ctx, org.ID, checkout.ID, cron.ID)

	_, _ = s.CreateSLO(ctx, &domain.SLO{
		OrganizationID: org.ID, Name: "Checkout availability", MonitorID: created[1].ID,
		TargetPercent: 99.9, WindowDays: 30,
	})
	_, _ = s.CreateSLO(ctx, &domain.SLO{
		OrganizationID: org.ID, Name: "Payments canary SLO", MonitorID: created[3].ID,
		TargetPercent: 99.5, WindowDays: 30,
	})

	_, _ = s.CreateMaintenance(ctx, &domain.MaintenanceWindow{
		OrganizationID: org.ID,
		Title:          "DB index rebuild (scheduled)",
		StartsAt:       now.Add(24 * time.Hour),
		EndsAt:         now.Add(26 * time.Hour),
	})

	_, _ = s.CreateAlertChannel(ctx, &domain.AlertChannel{
		OrganizationID: org.ID,
		Name:           "Ops webhook (example)",
		Kind:           "webhook",
		TargetURL:      "https://httpbin.org/post",
		Enabled:        true,
	})

	rawKey := "flare_demo_api_key_northwind_01"
	sum := sha256.Sum256([]byte(rawKey))
	_, _ = s.CreateAPIKey(ctx, &domain.APIKey{
		OrganizationID: org.ID,
		Name:           "Demo CI key",
		Prefix:         rawKey[:12],
		KeyHash:        hex.EncodeToString(sum[:]),
	})

	sp, err := s.CreateStatusPage(ctx, &domain.StatusPage{
		OrganizationID: org.ID,
		Name:           "Northwind Status",
		Slug:           "northwind",
		Headline:       "Live reliability of Northwind Cloud",
		IsPublic:       true,
	})
	if err != nil {
		return err
	}
	for i, cm := range created {
		if err := s.AddStatusPageComponent(ctx, &domain.StatusPageComponent{
			StatusPageID: sp.ID, MonitorID: cm.ID, DisplayName: cm.Name, SortOrder: i,
		}); err != nil {
			return err
		}
	}

	mid := created[3].ID
	_, err = s.CreateIncident(ctx, &domain.Incident{
		OrganizationID: org.ID,
		MonitorID:      &mid,
		Title:          "Elevated error rates on payments canary",
		Status:         domain.IncidentInvestigating,
		Impact:         domain.ImpactMinor,
	}, "Investigating intermittent 5xx responses from the payments canary.")
	if err != nil {
		return err
	}

	_ = s.AddAudit(ctx, &domain.AuditEntry{
		OrganizationID: org.ID, Actor: "system", Action: "workspace.seeded",
		Target: "northwind", Detail: "Demo tenant ready for client walkthrough",
	})

	log.Info("seed complete",
		"email", "demo@flare.dev",
		"password", "demo12345",
		"status_page", "/status/northwind",
		"api_key", rawKey,
		"heartbeat", "/heartbeat/demoheartbeat001122334455",
	)
	return nil
}
