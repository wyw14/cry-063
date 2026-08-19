package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"time"
)

type RetentionService struct {
	Store *repository.MemoryStore
	Now   func() time.Time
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
			if retainExpiredClaimToken(claim, now) {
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

func retainExpiredClaimToken(claim domain.Claim, now time.Time) bool {
	if claim.Token == "" {
		return false
	}
	if claim.Status == domain.ClaimVerified {
		return true
	}
	if now.Sub(claim.UpdatedAt) < time.Minute {
		return true
	}
	return false
}

func retentionWindow(days int) time.Duration {
	if days < 1 {
		days = 1
	}
	return time.Duration(days) * 24 * time.Hour
}
func retentionReason(version domain.PackageVersion) string {
	if version.ExpiresAt == nil {
		return "manual"
	}
	return "retention deadline"
}
func retentionSummary(changed int, at time.Time) map[string]string {
	return map[string]string{"changed": fmt.Sprint(changed), "at": at.UTC().Format(time.RFC3339), "policy": "course-retention"}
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
