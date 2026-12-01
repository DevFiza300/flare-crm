package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

type IncidentService struct {
	store *store.Store
}

func NewIncidentService(s *store.Store) *IncidentService {
	return &IncidentService{store: s}
}

type CreateIncidentInput struct {
	Title     string
	Impact    domain.IncidentImpact
	Message   string
	MonitorID *int64
}

func (s *IncidentService) Create(ctx context.Context, orgID int64, in CreateIncidentInput) (*domain.Incident, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	if in.Title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrValidation)
	}
	if in.Message == "" {
		in.Message = "We are investigating this issue."
	}
	if in.Impact == "" {
		in.Impact = domain.ImpactMinor
	}
	return s.store.CreateIncident(ctx, &domain.Incident{
		OrganizationID: orgID,
		MonitorID:      in.MonitorID,
		Title:          in.Title,
		Status:         domain.IncidentInvestigating,
		Impact:         in.Impact,
	}, in.Message)
}

func (s *IncidentService) List(ctx context.Context, orgID int64, openOnly bool) ([]domain.Incident, error) {
	return s.store.ListIncidents(ctx, orgID, openOnly)
}

func (s *IncidentService) Get(ctx context.Context, orgID, id int64) (*domain.Incident, error) {
	inc, err := s.store.GetIncident(ctx, id)
	if err != nil {
		return nil, err
	}
	if inc.OrganizationID != orgID {
		return nil, ErrForbidden
	}
	return inc, nil
}

func (s *IncidentService) AddUpdate(ctx context.Context, orgID, id int64, status domain.IncidentStatus, message string) error {
	inc, err := s.Get(ctx, orgID, id)
	if err != nil {
		return err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("%w: message is required", ErrValidation)
	}
	_ = inc
	return s.store.AddIncidentUpdate(ctx, id, status, message)
}
