package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

type ReliabilityService struct {
	store *store.Store
}

func NewReliabilityService(s *store.Store) *ReliabilityService {
	return &ReliabilityService{store: s}
}

func (r *ReliabilityService) ListServices(ctx context.Context, orgID int64) ([]domain.ServiceNode, error) {
	return r.store.ListServices(ctx, orgID)
}

func (r *ReliabilityService) CreateService(ctx context.Context, orgID int64, name, tier string, monitorID *int64) (*domain.ServiceNode, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrValidation)
	}
	switch tier {
	case "edge", "api", "worker", "data":
	default:
		tier = "api"
	}
	return r.store.CreateService(ctx, &domain.ServiceNode{
		OrganizationID: orgID,
		Name:           name,
		Tier:           tier,
		MonitorID:      monitorID,
	})
}

func (r *ReliabilityService) AddDependency(ctx context.Context, orgID, fromID, toID int64) error {
	if fromID == toID {
		return fmt.Errorf("%w: service cannot depend on itself", ErrValidation)
	}
	return r.store.AddServiceDep(ctx, orgID, fromID, toID)
}

func (r *ReliabilityService) BlastRadius(ctx context.Context, orgID, serviceID int64) (*domain.BlastRadius, error) {
	services, err := r.store.ListServices(ctx, orgID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]domain.ServiceNode{}
	for _, s := range services {
		byID[s.ID] = s
	}
	root, ok := byID[serviceID]
	if !ok {
		return nil, store.ErrNotFound
	}

	seen := map[int64]bool{serviceID: true}
	queue := []int64{serviceID}
	var affected []domain.ServiceNode
	depth := 0
	for len(queue) > 0 {
		n := len(queue)
		depth++
		for i := 0; i < n; i++ {
			cur := queue[0]
			queue = queue[1:]
			for _, dep := range byID[cur].Dependents {
				if seen[dep] {
					continue
				}
				seen[dep] = true
				affected = append(affected, byID[dep])
				queue = append(queue, dep)
			}
		}
	}
	return &domain.BlastRadius{Root: root, Affected: affected, Depth: depth - 1}, nil
}

func (r *ReliabilityService) ListSLOs(ctx context.Context, orgID int64) ([]domain.SLO, error) {
	slos, err := r.store.ListSLOs(ctx, orgID)
	if err != nil {
		return nil, err
	}
	atRisk := 0
	for i := range slos {
		up, _ := r.store.UptimePercent(ctx, slos[i].MonitorID, slos[i].WindowDays)
		slos[i].CurrentUptime = up
		allowedFail := 100 - slos[i].TargetPercent
		usedFail := 100 - up
		if allowedFail <= 0 {
			slos[i].ErrorBudgetPct = 0
			slos[i].BudgetRemaining = 0
			slos[i].Burning = true
		} else {
			slos[i].ErrorBudgetPct = (usedFail / allowedFail) * 100
			if slos[i].ErrorBudgetPct < 0 {
				slos[i].ErrorBudgetPct = 0
			}
			slos[i].BudgetRemaining = 100 - slos[i].ErrorBudgetPct
			if slos[i].BudgetRemaining < 0 {
				slos[i].BudgetRemaining = 0
			}
			slos[i].Burning = up < slos[i].TargetPercent || slos[i].BudgetRemaining < 25
		}
		if mon, err := r.store.GetMonitor(ctx, slos[i].MonitorID); err == nil {
			slos[i].Monitor = mon
		}
		if slos[i].Burning {
			atRisk++
		}
	}
	_ = atRisk
	return slos, nil
}

func (r *ReliabilityService) CreateSLO(ctx context.Context, orgID int64, name string, monitorID int64, target float64, windowDays int) (*domain.SLO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrValidation)
	}
	if target <= 0 || target > 100 {
		target = 99.9
	}
	if windowDays <= 0 {
		windowDays = 30
	}
	mon, err := r.store.GetMonitor(ctx, monitorID)
	if err != nil || mon.OrganizationID != orgID {
		return nil, fmt.Errorf("%w: invalid monitor", ErrValidation)
	}
	return r.store.CreateSLO(ctx, &domain.SLO{
		OrganizationID: orgID,
		Name:           name,
		MonitorID:      monitorID,
		TargetPercent:  target,
		WindowDays:     windowDays,
	})
}

func (r *ReliabilityService) CountSLOsAtRisk(ctx context.Context, orgID int64) (int, error) {
	slos, err := r.ListSLOs(ctx, orgID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, s := range slos {
		if s.Burning {
			n++
		}
	}
	return n, nil
}

func (r *ReliabilityService) ListMaintenance(ctx context.Context, orgID int64) ([]domain.MaintenanceWindow, error) {
	return r.store.ListMaintenance(ctx, orgID)
}

func (r *ReliabilityService) CreateMaintenance(ctx context.Context, orgID int64, title string, starts, ends time.Time) (*domain.MaintenanceWindow, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("%w: title required", ErrValidation)
	}
	if !ends.After(starts) {
		return nil, fmt.Errorf("%w: end must be after start", ErrValidation)
	}
	return r.store.CreateMaintenance(ctx, &domain.MaintenanceWindow{
		OrganizationID: orgID,
		Title:          title,
		StartsAt:       starts,
		EndsAt:         ends,
	})
}

func (r *ReliabilityService) ListAlertChannels(ctx context.Context, orgID int64) ([]domain.AlertChannel, error) {
	return r.store.ListAlertChannels(ctx, orgID)
}

func (r *ReliabilityService) CreateAlertChannel(ctx context.Context, orgID int64, name, target string) (*domain.AlertChannel, error) {
	name = strings.TrimSpace(name)
	target = strings.TrimSpace(target)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrValidation)
	}
	u, err := url.ParseRequestURI(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%w: webhook url must be http(s)", ErrValidation)
	}
	return r.store.CreateAlertChannel(ctx, &domain.AlertChannel{
		OrganizationID: orgID,
		Name:           name,
		Kind:           "webhook",
		TargetURL:      target,
		Enabled:        true,
	})
}

func (r *ReliabilityService) CreateAPIKey(ctx context.Context, orgID int64, name string) (*domain.APIKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "default"
	}
	rawBytes := make([]byte, 24)
	if _, err := rand.Read(rawBytes); err != nil {
		return nil, "", err
	}
	raw := "flare_" + hex.EncodeToString(rawBytes)
	sum := sha256.Sum256([]byte(raw))
	hash := hex.EncodeToString(sum[:])
	prefix := raw[:12]
	key, err := r.store.CreateAPIKey(ctx, &domain.APIKey{
		OrganizationID: orgID,
		Name:           name,
		Prefix:         prefix,
		KeyHash:        hash,
	})
	if err != nil {
		return nil, "", err
	}
	_ = r.store.AddAudit(ctx, &domain.AuditEntry{
		OrganizationID: orgID,
		Actor:          "user",
		Action:         "api_key.created",
		Target:         prefix,
		Detail:         name,
	})
	return key, raw, nil
}

func (r *ReliabilityService) ListAPIKeys(ctx context.Context, orgID int64) ([]domain.APIKey, error) {
	return r.store.ListAPIKeys(ctx, orgID)
}

func (r *ReliabilityService) ResolveAPIKey(ctx context.Context, raw string) (*domain.APIKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, store.ErrNotFound
	}
	sum := sha256.Sum256([]byte(raw))
	hash := hex.EncodeToString(sum[:])
	key, err := r.store.GetAPIKeyByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	_ = r.store.TouchAPIKey(ctx, key.ID)
	return key, nil
}

func (r *ReliabilityService) ListAudit(ctx context.Context, orgID int64) ([]domain.AuditEntry, error) {
	return r.store.ListAudit(ctx, orgID, 40)
}
