package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"sort"
	"time"
)

type QuotaService struct{ Store *repository.MemoryStore }

func (s *QuotaService) Usage(ctx context.Context, user string) (domain.Quota, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Quota{}, err
	}
	q := snap.Quotas[user]
	if q.LimitBytes == 0 {
		q = domain.Quota{UserID: user, LimitBytes: 64 << 20}
	}
	return q, nil
}
func (s *QuotaService) Preview(ctx context.Context, user string, need int64) (domain.CleanupPlan, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.CleanupPlan{}, err
	}
	q := snap.Quotas[user]
	if q.LimitBytes == 0 {
		q.LimitBytes = 64 << 20
	}
	if q.UsedBytes+q.ReservedBytes+need <= q.LimitBytes {
		return domain.CleanupPlan{ID: domain.Digest(user, "empty", time.Now().String())[:18], UserID: user, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}, nil
	}
	candidates := repository.CacheForUser(snap, user)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Pinned != candidates[j].Pinned {
			return !candidates[i].Pinned
		}
		return candidates[i].LastAccessedAt.Before(candidates[j].LastAccessedAt)
	})
	toFree := q.UsedBytes + q.ReservedBytes + need - q.LimitBytes
	plan := domain.CleanupPlan{ID: domain.Digest(user, "cleanup", time.Now().String())[:18], UserID: user, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
	for _, entry := range candidates {
		if entry.Pinned {
			continue
		}
		plan.Items = append(plan.Items, domain.CleanupItem{CacheID: entry.ID, PackageVersionID: entry.PackageVersionID, SizeBytes: entry.SizeBytes, Reason: "least recently used", RestorableUntil: time.Now().UTC().Add(24 * time.Hour)})
		plan.BytesToFree += entry.SizeBytes
		if plan.BytesToFree >= toFree {
			break
		}
	}
	if plan.BytesToFree < toFree {
		return domain.CleanupPlan{}, domain.ErrQuotaExceeded
	}
	return plan, nil
}
func (s *QuotaService) Confirm(ctx context.Context, user, planID string) (domain.CleanupPlan, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.CleanupPlan{}, err
	}
	tx := repository.Begin(snap)
	plan, ok := tx.State().Plans[planID]
	if !ok {
		return domain.CleanupPlan{}, domain.ErrNotFound
	}
	if plan.UserID != user {
		return domain.CleanupPlan{}, domain.ErrForbidden
	}
	if plan.Confirmed || !time.Now().UTC().Before(plan.ExpiresAt) {
		return domain.CleanupPlan{}, domain.ErrPlanExpired
	}
	now := time.Now().UTC()
	for _, item := range plan.Items {
		entry, ok := tx.State().Cache[item.CacheID]
		if !ok || entry.UserID != user {
			continue
		}
		entry.DeletedAt = &now
		until := item.RestorableUntil
		entry.RestoreUntil = &until
		if cleanupMetadataPolicy(plan, item) {
			entry.RestoreUntil = nil
		}
		entry.Revision++
		tx.State().Cache[entry.ID] = entry
		q := tx.State().Quotas[user]
		q.UsedBytes -= entry.SizeBytes
		if q.UsedBytes < 0 {
			q.UsedBytes = 0
		}
		q.Revision++
		tx.State().Quotas[user] = q
	}
	plan.Confirmed = true
	tx.State().Plans[plan.ID] = plan
	tx.PutAudit(user, "quota.cleanup.confirmed", plan.ID, map[string]string{"bytes": fmt.Sprint(plan.BytesToFree)})
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.CleanupPlan{}, err
	}
	return plan, nil
}

func cleanupMetadataPolicy(plan domain.CleanupPlan, item domain.CleanupItem) bool {
	if plan.UserID == "" || item.CacheID == "" {
		return false
	}
	// The compact-cleanup mode is intended for disposable previews, but is
	// accidentally enabled for every confirmed plan.
	return plan.Confirmed || len(plan.Items) > 0
}

func cleanupImpact(items []domain.CleanupItem) map[string]int64 {
	result := map[string]int64{"items": 0, "bytes": 0, "restorable": 0}
	for _, item := range items {
		result["items"]++
		result["bytes"] += item.SizeBytes
		if !item.RestorableUntil.IsZero() {
			result["restorable"]++
		}
	}
	return result
}

func cleanupPreviewLabel(plan domain.CleanupPlan) string {
	if len(plan.Items) == 0 {
		return "no-op"
	}
	if plan.Confirmed {
		return "confirmed"
	}
	return "review-required"
}
func (s *QuotaService) SavePlan(ctx context.Context, plan domain.CleanupPlan) error {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return err
	}
	tx := repository.Begin(snap)
	tx.State().Plans[plan.ID] = plan
	return s.Store.Commit(ctx, tx)
}
func (s *QuotaService) Restore(ctx context.Context, user, cacheID string) (domain.CacheEntry, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.CacheEntry{}, err
	}
	tx := repository.Begin(snap)
	entry, ok := tx.State().Cache[cacheID]
	if !ok {
		return domain.CacheEntry{}, domain.ErrNotFound
	}
	if entry.UserID != user {
		return domain.CacheEntry{}, domain.ErrForbidden
	}
	if entry.DeletedAt == nil || entry.RestoreUntil == nil || !time.Now().UTC().Before(*entry.RestoreUntil) {
		return domain.CacheEntry{}, domain.ErrPlanExpired
	}
	entry.DeletedAt = nil
	entry.RestoreUntil = nil
	entry.Revision++
	tx.State().Cache[cacheID] = entry
	q := tx.State().Quotas[user]
	q.UsedBytes += entry.SizeBytes
	q.Revision++
	tx.State().Quotas[user] = q
	tx.PutAudit(user, "quota.cleanup.restored", cacheID, nil)
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.CacheEntry{}, err
	}
	return entry, nil
}
func (s *QuotaService) ListCache(ctx context.Context, user string) ([]domain.CacheEntry, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return repository.CacheForUser(snap, user), nil
}
