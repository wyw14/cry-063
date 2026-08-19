package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"time"
)

type AccessService struct {
	Store  *repository.MemoryStore
	Grants map[string]domain.AccessGrant
}

func NewAccessService(store *repository.MemoryStore) *AccessService {
	return &AccessService{Store: store, Grants: map[string]domain.AccessGrant{}}
}

func (s *AccessService) Grant(ctx context.Context, actor string, grant domain.AccessGrant) (domain.AccessGrant, error) {
	if err := ctx.Err(); err != nil {
		return domain.AccessGrant{}, err
	}
	if actor != "admin" {
		return domain.AccessGrant{}, domain.ErrForbidden
	}
	if grant.UserID == "" {
		return domain.AccessGrant{}, domain.ErrValidation
	}
	if grant.ID == "" {
		grant.ID = domain.Digest(grant.UserID, grant.PackageID, string(grant.Role))[:18]
	}
	if grant.ValidFrom.IsZero() {
		grant.ValidFrom = time.Now().UTC()
	}
	grant.Revision++
	s.Grants[grant.ID] = grant
	return grant, nil
}

func (s *AccessService) Authorize(ctx context.Context, user, packageID, action string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return err
	}
	p, ok := snap.Packages[packageID]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	for _, grant := range s.Grants {
		if grant.UserID == user {
			if err := grant.Allows(p, action, now); err == nil {
				return nil
			}
		}
	}
	return domain.ErrForbidden
}

func (s *AccessService) Revoke(ctx context.Context, actor, id string) (domain.AccessGrant, error) {
	if err := ctx.Err(); err != nil {
		return domain.AccessGrant{}, err
	}
	if actor != "admin" {
		return domain.AccessGrant{}, domain.ErrForbidden
	}
	grant, ok := s.Grants[id]
	if !ok {
		return domain.AccessGrant{}, domain.ErrNotFound
	}
	now := time.Now().UTC()
	grant.RevokedAt = &now
	grant.Revision++
	s.Grants[id] = grant
	return grant, nil
}
