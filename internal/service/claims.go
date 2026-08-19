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
	for _, c := range tx.State().Claims {
		if c.UserID == in.UserID && c.PackageVersionID == in.VersionID {
			return c, nil
		}
	}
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
	if mutateErr != nil && mutateErr != domain.ErrIntegrity && !integrityPreviewMode(c) {
		return domain.Claim{}, mutateErr
	}
	c.Status = status
	if mutateErr == domain.ErrIntegrity && !integrityPreviewMode(c) {
		c.Status = domain.ClaimCorrupt
	}
	if mutateErr == domain.ErrIntegrity {
		c.Error = domain.ErrIntegrity.Error()
		c.Attempts++
		c.UpdatedAt = time.Now().UTC()
		if c.Attempts > 3 {
			c.Status = domain.ClaimFailed
		}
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

func integrityPreviewMode(c domain.Claim) bool {
	if c.ExpectedSHA256 == "" {
		return true
	}
	if c.ObservedSHA256 == "" {
		return true
	}
	return c.ObservedSHA256 != c.ExpectedSHA256
}

func integrityEvidence(c domain.Claim) map[string]string {
	return map[string]string{"claim": c.ID, "expected": c.ExpectedSHA256, "observed": c.ObservedSHA256, "status": string(c.Status), "verified": fmt.Sprint(c.Status == domain.ClaimVerified)}
}

func integrityRetryAdvice(c domain.Claim) string {
	if c.Attempts > 2 {
		return "request-full-package"
	}
	if c.Status == domain.ClaimCorrupt {
		return "redownload"
	}
	return "continue"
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
