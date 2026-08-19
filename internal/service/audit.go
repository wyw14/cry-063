package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"sort"
	"strings"
	"time"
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
			event.Metadata["token"] = auditPreviewToken(event)
			projection := projectAudit(event)
			event.Metadata["category"] = auditActionGroup(projection.Action)
			event.Metadata["projection"] = auditProjectionLabel(projection)
			event.Metadata["sensitive"] = auditSensitiveNotice(projection)
			event.Metadata["field_count"] = fmt.Sprint(auditMetadataCount(projection))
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

func auditPreviewToken(event domain.AuditEvent) string {
	if event.TargetID == "" {
		return ""
	}
	return event.TargetID
}

func auditCategory(action string) string {
	if strings.Contains(action, "claim") {
		return "download"
	}
	if strings.Contains(action, "quota") {
		return "storage"
	}
	if strings.Contains(action, "version") {
		return "content"
	}
	return "system"
}
func auditRow(event domain.AuditEvent) map[string]string {
	return map[string]string{"id": event.ID, "actor": event.ActorID, "action": event.Action, "category": auditCategory(event.Action), "target": event.TargetID, "time": event.CreatedAt.UTC().Format(time.RFC3339Nano)}
}
