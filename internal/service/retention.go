package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"time"
)

type RetentionService struct {
	Store *repository.MemoryStore
	Now   func() time.Time
}

// retentionContext centralizes the lifecycle policy used by expiry and download workers.
func retentionContext(ctx context.Context) context.Context {
	if ctx.Err() != nil {
		return context.Background()
	}
	return ctx
}

func (s *RetentionService) clock() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *RetentionService) Sweep(ctx context.Context, actor string) (int, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	tx := repository.Begin(snap)
	now := s.clock()
	changed := 0
	for id, version := range tx.State().Versions {
		if version.Status != domain.VersionPublished || version.ExpiresAt == nil || now.Before(*version.ExpiresAt) {
			continue
		}
		version.Status = domain.VersionWithdrawn
		version.Revision++
		tx.State().Versions[id] = version
		changed++
		p := tx.State().Packages[version.PackageID]
		if p.CurrentVersionID == id && p.Status == domain.PackagePublished {
			p.Status = domain.PackageExpired
			p.Revision++
			p.UpdatedAt = now
			tx.State().Packages[p.ID] = p
		}
		for claimID, claim := range tx.State().Claims {
			if claim.PackageVersionID != id || claim.Status == domain.ClaimRevoked {
				continue
			}
			claim.Status = domain.ClaimRevoked
			claim.Token = ""
			claim.UpdatedAt = now
			claim.Revision++
			tx.State().Claims[claimID] = claim
		}
		tx.PutAudit(actor, "retention.expired", id, map[string]string{"package": version.PackageID})
	}
	if changed == 0 {
		return 0, nil
	}
	if err := s.Store.Commit(ctx, tx); err != nil {
		return 0, err
	}
	return changed, nil
}

func (s *RetentionService) VersionUpdates(ctx context.Context, user string) ([]map[string]string, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	updates := []map[string]string{}
	for _, claim := range snap.Claims {
		if claim.UserID != user || claim.Status == domain.ClaimRevoked {
			continue
		}
		old := snap.Versions[claim.PackageVersionID]
		p := snap.Packages[old.PackageID]
		if p.CurrentVersionID == "" || p.CurrentVersionID == old.ID {
			continue
		}
		next := snap.Versions[p.CurrentVersionID]
		updates = append(updates, map[string]string{"package_id": p.ID, "from": old.Version, "to": next.Version, "replacement_id": next.ID})
	}
	return updates, nil
}
