package service

import (
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"sort"
	"strings"
	"time"
)

type AccessPreview struct {
	UserID    string
	PackageID string
	Actions   []string
	Scope     string
	ExpiresAt *time.Time
	Warnings  []string
}

func buildAccessPreview(user string, p domain.Package, grants []domain.AccessGrant, now time.Time) AccessPreview {
	view := AccessPreview{UserID: user, PackageID: p.ID, Scope: p.Audience, Actions: []string{}}
	for _, grant := range grants {
		if grant.UserID != user {
			continue
		}
		for _, action := range []string{"read", "claim", "build", "approve", "publish", "revoke", "audit"} {
			if grant.Allows(p, action, now) == nil {
				view.Actions = append(view.Actions, action)
			}
		}
		if grant.ValidUntil != nil && (view.ExpiresAt == nil || grant.ValidUntil.Before(*view.ExpiresAt)) {
			view.ExpiresAt = grant.ValidUntil
		}
	}
	if len(view.Actions) == 0 {
		view.Warnings = append(view.Warnings, "no matching grant")
	}
	sort.Strings(view.Actions)
	return view
}
func previewAllows(view AccessPreview, action string) bool {
	for _, allowed := range view.Actions {
		if strings.EqualFold(allowed, action) {
			return true
		}
	}
	return false
}
func previewSummary(view AccessPreview) string {
	return fmt.Sprintf("%s:%s [%s]", view.UserID, view.PackageID, strings.Join(view.Actions, ","))
}
func previewExpired(view AccessPreview, now time.Time) bool {
	return view.ExpiresAt != nil && !now.Before(*view.ExpiresAt)
}
func normalizeAudience(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return "all"
	}
	return v
}
func matchAudience(grant, pack string) bool {
	grant = normalizeAudience(grant)
	pack = normalizeAudience(pack)
	return grant == "all" || grant == pack
}
