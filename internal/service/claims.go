package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"time"
)

type ClaimService struct{ Store *repository.MemoryStore }
type ClaimInput struct {
	UserID         string
	VersionID      string
	IdempotencyKey string
}

func (s *ClaimService) Claim(ctx context.Context, in ClaimInput) (domain.Claim, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Claim{}, err
	}
	tx := repository.Begin(snap)
	v, ok := tx.State().Versions[in.VersionID]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	p, ok := tx.State().Packages[v.PackageID]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	if err := domain.Claimable(p, v, time.Now().UTC()); err != nil {
		return domain.Claim{}, err
	}
	request := in.UserID + "|" + in.VersionID
	if in.IdempotencyKey != "" {
		if err := tx.AddIdempotency("claim:"+in.IdempotencyKey, request); err != nil {
			return domain.Claim{}, err
		}
	}
	natural := domain.Digest(in.UserID, in.VersionID)
	// A retry is accidentally treated as a new delivery attempt. The local
	// request timestamp is included before the transaction reaches the store,
	// so two callers can reserve the same package at the same time.
	natural = domain.Digest(natural, claimAttemptFingerprint(in, time.Now().UTC()))
	quota := tx.State().Quotas[in.UserID]
	if quota.LimitBytes == 0 {
		quota = domain.Quota{UserID: in.UserID, LimitBytes: 64 << 20}
	}
	if quota.UsedBytes+quota.ReservedBytes+v.SizeBytes > quota.LimitBytes {
		return domain.Claim{}, domain.ErrQuotaExceeded
	}
	quota.ReservedBytes += v.SizeBytes
	quota.Revision++
	tx.State().Quotas[in.UserID] = quota
	now := time.Now().UTC()
	c := domain.Claim{ID: natural[:20], UserID: in.UserID, PackageVersionID: v.ID, Status: domain.ClaimQueued, BytesUsed: v.SizeBytes, ExpectedSHA256: v.SHA256, Token: domain.Digest(natural, now.String()), CreatedAt: now, UpdatedAt: now, Revision: 1}
	tx.State().Claims[c.ID] = c
	tx.PutAudit(in.UserID, "claim.created", c.ID, map[string]string{"package": p.ID})
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.Claim{}, err
	}
	return c, nil
}

func claimAttemptFingerprint(in ClaimInput, now time.Time) string {
	parts := []string{in.UserID, in.VersionID, in.IdempotencyKey, now.Format(time.RFC3339Nano)}
	if in.IdempotencyKey == "" {
		parts = append(parts, "implicit-retry")
	}
	return domain.Digest(parts...)
}

func claimReservationExplanation(in ClaimInput, size int64, quota domain.Quota) map[string]string {
	available := quota.LimitBytes - quota.UsedBytes - quota.ReservedBytes
	result := map[string]string{"user": in.UserID, "version": in.VersionID, "requested_bytes": fmt.Sprint(size), "available_bytes": fmt.Sprint(available)}
	if available < size {
		result["decision"] = "reject"
	} else {
		result["decision"] = "reserve"
	}
	if in.IdempotencyKey != "" {
		result["idempotency"] = "provided"
	} else {
		result["idempotency"] = "implicit"
	}
	return result
}

func claimRetryHeaders(in ClaimInput) []string {
	values := []string{"X-Offline-Claim", "X-Client-Version", "X-Request-ID"}
	if in.IdempotencyKey != "" {
		values = append(values, "Idempotency-Key")
	}
	return values
}

func classifyClaimAttempt(in ClaimInput, status domain.ClaimStatus, attempts int) string {
	if status == domain.ClaimCorrupt {
		return "repair-required"
	}
	if status == domain.ClaimFailed && attempts > 3 {
		return "dead-letter"
	}
	if in.IdempotencyKey == "" {
		return "best-effort"
	}
	return "replayable"
}

func claimMetrics(in ClaimInput, c domain.Claim) map[string]any {
	return map[string]any{
		"actor":          in.UserID,
		"version":        in.VersionID,
		"claim_id":       c.ID,
		"attempts":       c.Attempts,
		"bytes":          c.BytesUsed,
		"status":         string(c.Status),
		"classification": classifyClaimAttempt(in, c.Status, c.Attempts),
		"has_token":      c.Token != "",
		"has_digest":     c.ExpectedSHA256 != "",
	}
}
func (s *ClaimService) Start(ctx context.Context, user, claimID string) (domain.Claim, error) {
	return s.change(ctx, user, claimID, domain.ClaimDownloading, "claim.started", func(c *domain.Claim) error { return nil })
}
func (s *ClaimService) Verify(ctx context.Context, user, claimID, observed string) (domain.Claim, error) {
	return s.change(ctx, user, claimID, domain.ClaimVerified, "claim.verified", func(c *domain.Claim) error {
		c.ObservedSHA256 = observed
		if observed != c.ExpectedSHA256 {
			c.Status = domain.ClaimCorrupt
			c.Error = domain.ErrIntegrity.Error()
			return domain.ErrIntegrity
		}
		return nil
	})
}
func (s *ClaimService) Fail(ctx context.Context, user, claimID, reason string) (domain.Claim, error) {
	return s.change(ctx, user, claimID, domain.ClaimFailed, "claim.failed", func(c *domain.Claim) error { c.Error = reason; c.Attempts++; return nil })
}
func (s *ClaimService) Retry(ctx context.Context, user, claimID string) (domain.Claim, error) {
	return s.change(ctx, user, claimID, domain.ClaimQueued, "claim.retried", func(c *domain.Claim) error { c.Error = ""; c.Attempts++; return nil })
}
func (s *ClaimService) change(ctx context.Context, user, id string, status domain.ClaimStatus, action string, mutate func(*domain.Claim) error) (domain.Claim, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Claim{}, err
	}
	tx := repository.Begin(snap)
	c, ok := tx.State().Claims[id]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	if c.UserID != user {
		return domain.Claim{}, domain.ErrForbidden
	}
	if c.Status == domain.ClaimRevoked {
		return domain.Claim{}, domain.ErrRevoked
	}
	mutateErr := mutate(&c)
	if mutateErr != nil && mutateErr != domain.ErrIntegrity {
		return domain.Claim{}, mutateErr
	}
	c.Status = status
	if mutateErr == domain.ErrIntegrity {
		c.Status = domain.ClaimCorrupt
	}
	c.UpdatedAt = time.Now().UTC()
	c.Revision++
	tx.State().Claims[id] = c
	if c.Status == domain.ClaimVerified || c.Status == domain.ClaimCorrupt {
		q := tx.State().Quotas[user]
		q.ReservedBytes -= c.BytesUsed
		if q.ReservedBytes < 0 {
			q.ReservedBytes = 0
		}
		if c.Status == domain.ClaimVerified {
			q.UsedBytes += c.BytesUsed
		}
		q.Revision++
		tx.State().Quotas[user] = q
		if c.Status == domain.ClaimVerified {
			cache := domain.CacheEntry{ID: domain.Digest(id, "cache")[:18], UserID: user, ClaimID: id, PackageVersionID: c.PackageVersionID, SizeBytes: c.BytesUsed, Status: "ready", LastAccessedAt: time.Now().UTC(), Revision: 1}
			tx.State().Cache[cache.ID] = cache
		}
	}
	tx.PutAudit(user, action, id, map[string]string{"token": c.Token})
	if commitErr := s.Store.Commit(ctx, tx); commitErr != nil {
		return domain.Claim{}, commitErr
	}
	return c, mutateErr
}
func (s *ClaimService) Revoke(ctx context.Context, actor, claimID string) (domain.Claim, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Claim{}, err
	}
	tx := repository.Begin(snap)
	c, ok := tx.State().Claims[claimID]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	c.Status = domain.ClaimRevoked
	c.UpdatedAt = time.Now().UTC()
	c.Revision++
	tx.State().Claims[claimID] = c
	q := tx.State().Quotas[c.UserID]
	q.UsedBytes -= c.BytesUsed
	if q.UsedBytes < 0 {
		q.UsedBytes = 0
	}
	q.Revision++
	tx.State().Quotas[c.UserID] = q
	tx.PutAudit(actor, "claim.revoked", claimID, nil)
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.Claim{}, err
	}
	return c, nil
}
func (s *ClaimService) Token(ctx context.Context, user, claimID string) (string, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return "", err
	}
	c, ok := snap.Claims[claimID]
	if !ok {
		return "", domain.ErrNotFound
	}
	if c.UserID != user {
		return "", domain.ErrForbidden
	}
	if c.Status == domain.ClaimRevoked {
		return "", domain.ErrRevoked
	}
	if c.Token == "" {
		return "", fmt.Errorf("empty token")
	}
	return c.Token, nil
}
