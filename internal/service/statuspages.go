package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

type StatusPageService struct {
	store *store.Store
}

func NewStatusPageService(s *store.Store) *StatusPageService {
	return &StatusPageService{store: s}
}

type CreateStatusPageInput struct {
	Name      string
	Slug      string
	Headline  string
	MonitorIDs []int64
}

func (s *StatusPageService) Create(ctx context.Context, orgID int64, in CreateStatusPageInput) (*domain.StatusPage, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = slugify(in.Slug)
	if in.Slug == "" {
		in.Slug = slugify(in.Name)
	}
	in.Headline = strings.TrimSpace(in.Headline)
	if in.Name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrValidation)
	}
	if in.Headline == "" {
		in.Headline = "Current system status"
	}

	sp, err := s.store.CreateStatusPage(ctx, &domain.StatusPage{
		OrganizationID: orgID,
		Name:           in.Name,
		Slug:           in.Slug,
		Headline:       in.Headline,
		IsPublic:       true,
	})
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("%w: slug already taken", ErrValidation)
		}
		return nil, err
	}

	for i, mid := range in.MonitorIDs {
		mon, err := s.store.GetMonitor(ctx, mid)
		if err != nil || mon.OrganizationID != orgID {
			continue
		}
		_ = s.store.AddStatusPageComponent(ctx, &domain.StatusPageComponent{
			StatusPageID: sp.ID,
			MonitorID:    mid,
			DisplayName:  mon.Name,
			SortOrder:    i,
		})
	}
	return sp, nil
}

func (s *StatusPageService) List(ctx context.Context, orgID int64) ([]domain.StatusPage, error) {
	return s.store.ListStatusPages(ctx, orgID)
}

func (s *StatusPageService) PublicView(ctx context.Context, slug string) (*domain.StatusPage, []domain.StatusPageComponent, []domain.Incident, error) {
	sp, err := s.store.GetStatusPageBySlug(ctx, slug)
	if err != nil {
		return nil, nil, nil, err
	}
	if !sp.IsPublic {
		return nil, nil, nil, store.ErrNotFound
	}
	components, err := s.store.ListStatusPageComponents(ctx, sp.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	incidents, err := s.store.ListIncidents(ctx, sp.OrganizationID, false)
	if err != nil {
		return nil, nil, nil, err
	}
	// Keep recent 10 for public page.
	if len(incidents) > 10 {
		incidents = incidents[:10]
	}
	for i := range incidents {
		full, err := s.store.GetIncident(ctx, incidents[i].ID)
		if err == nil {
			incidents[i] = *full
		}
	}
	return sp, components, incidents, nil
}
