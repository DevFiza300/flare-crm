package service

import (
	"context"
	"errors"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

type OrgService struct {
	store *store.Store
}

func NewOrgService(s *store.Store) *OrgService {
	return &OrgService{store: s}
}

func (o *OrgService) ListForUser(ctx context.Context, userID int64) ([]domain.Organization, error) {
	return o.store.ListOrganizationsForUser(ctx, userID)
}

func (o *OrgService) EnsureAccess(ctx context.Context, userID, orgID int64) (*domain.Organization, error) {
	ok, err := o.store.UserBelongsToOrg(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	org, err := o.store.GetOrganizationByID(ctx, orgID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrForbidden
		}
		return nil, err
	}
	return org, nil
}

func (o *OrgService) BySlug(ctx context.Context, userID int64, slug string) (*domain.Organization, error) {
	org, err := o.store.GetOrganizationBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	return o.EnsureAccess(ctx, userID, org.ID)
}
