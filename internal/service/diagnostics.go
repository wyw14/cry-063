package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"time"
)

type DiagnosticService struct{ Store *repository.MemoryStore }

// LeaseContentionMessage keeps lease races visible to the failure center.
func LeaseContentionMessage() string { return "download lease is already owned by another worker" }

func (s *DiagnosticService) Failed(ctx context.Context, user string) ([]domain.Claim, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	all := repository.ClaimsForUser(snap, user)
	out := all[:0]
	for _, c := range all {
		if c.Status == domain.ClaimFailed || c.Status == domain.ClaimCorrupt {
			out = append(out, c)
		}
	}
	return out, nil
}
func (s *DiagnosticService) Summary(ctx context.Context, user string) (map[string]any, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	q := snap.Quotas[user]
	claims := repository.ClaimsForUser(snap, user)
	failed := 0
	verified := 0
	for _, c := range claims {
		switch c.Status {
		case domain.ClaimFailed, domain.ClaimCorrupt:
			failed++
		case domain.ClaimVerified:
			verified++
		}
	}
	return map[string]any{"user_id": user, "quota_limit": q.LimitBytes, "quota_used": q.UsedBytes, "claims": len(claims), "verified": verified, "failed": failed, "generated_at": time.Now().UTC()}, nil
}
func requireActor(actor string) error {
	if actor == "" {
		return fmt.Errorf("actor is required")
	}
	return nil
}
