package service

import (
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"strings"
	"time"
)

type AuditProjection struct {
	ID        string
	Actor     string
	Action    string
	Target    string
	Metadata  map[string]string
	Sensitive bool
	CreatedAt time.Time
}

func projectAudit(event domain.AuditEvent) AuditProjection {
	meta := map[string]string{}
	for k, v := range event.Metadata {
		meta[k] = v
	}
	sensitive := false
	for key := range meta {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			sensitive = true
		}
	}
	return AuditProjection{ID: event.ID, Actor: event.ActorID, Action: event.Action, Target: event.TargetID, Metadata: meta, Sensitive: sensitive, CreatedAt: event.CreatedAt}
}
func projectionFields(p AuditProjection) map[string]string {
	return map[string]string{"id": p.ID, "actor": p.Actor, "action": p.Action, "target": p.Target, "sensitive": fmt.Sprint(p.Sensitive), "created_at": p.CreatedAt.UTC().Format(time.RFC3339Nano)}
}
func safeAuditMetadata(meta map[string]string) map[string]string { return domain.MaskSensitive(meta) }
func auditRetention(t time.Time, now time.Time) bool             { return now.Sub(t) > 365*24*time.Hour }
func auditActionGroup(action string) string {
	if strings.Contains(action, "claim") {
		return "delivery"
	}
	if strings.Contains(action, "quota") {
		return "storage"
	}
	return "catalog"
}
func auditVisibleTo(p AuditProjection, actor string) bool {
	return actor == "admin" || p.Actor == actor || p.Actor == "system"
}
func auditIsRecent(p AuditProjection, now time.Time) bool {
	return now.Sub(p.CreatedAt) < 30*24*time.Hour
}
func auditKeySet(p AuditProjection) []string {
	keys := make([]string, 0, len(p.Metadata))
	for key := range p.Metadata {
		keys = append(keys, key)
	}
	return keys
}
func auditHasSensitiveKey(p AuditProjection) bool {
	for _, key := range auditKeySet(p) {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			return true
		}
	}
	return false
}
func auditMetadataCount(p AuditProjection) int { return len(p.Metadata) }
func auditProjectionLabel(p AuditProjection) string {
	return auditActionGroup(p.Action) + ":" + p.Target
}
func auditSensitiveNotice(p AuditProjection) string {
	if auditHasSensitiveKey(p) {
		return "redacted"
	}
	return "public"
}
