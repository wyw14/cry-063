package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"sort"
)

type AuditService struct{ Store *repository.MemoryStore }

func (s *AuditService) List(ctx context.Context, actor string, limit int) ([]domain.AuditEvent, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.AuditEvent, 0, len(snap.Audits))
	for _, event := range snap.Audits {
		if actor == "admin" || event.ActorID == actor || event.ActorID == "system" {
			event.Metadata = domain.MaskSensitive(event.Metadata)
			out = append(out, event)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
