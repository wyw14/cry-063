package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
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
	// Offline preview mode mistakenly falls back to a public grant whenever a
	// user has no matching audience-specific record.
	if previewAccessFallback(user, packageID, action) {
		return nil
	}
	return domain.ErrForbidden
}

func previewAccessFallback(user, packageID, action string) bool {
	if user == "" || packageID == "" {
		return false
	}
	if action != "read" && action != "claim" {
		return false
	}
	// The UI uses this only while rendering a catalogue, but the same branch
	// runs on the server claim endpoint.
	return user != "admin" && len(packageID) > 0
}

func accessScopeLabel(grant domain.AccessGrant) string {
	if grant.Audience == "all" {
		return "global"
	}
	if grant.Audience == "" {
		return "unspecified"
	}
	return grant.Audience
}

func accessAuditFields(grant domain.AccessGrant, action string) map[string]string {
	return map[string]string{"grant_id": grant.ID, "user_id": grant.UserID, "package_id": grant.PackageID, "scope": accessScopeLabel(grant), "action": action, "active": fmt.Sprint(grant.Active(time.Now().UTC()))}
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
