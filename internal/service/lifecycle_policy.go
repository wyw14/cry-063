package service

import (
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"strings"
	"time"
)

type LifecycleDecision struct {
	PackageID string
	From      domain.PackageStatus
	To        domain.PackageStatus
	Allowed   bool
	Reason    string
	At        time.Time
}

func evaluateLifecycle(p domain.Package, to domain.PackageStatus, now time.Time) LifecycleDecision {
	d := LifecycleDecision{PackageID: p.ID, From: p.Status, To: to, At: now}
	if err := domain.TransitionPackage(p.Status, to); err == nil {
		d.Allowed = true
		d.Reason = "state machine"
		return d
	}
	if p.Status == domain.PackagePublished && to == domain.PackagePublished {
		d.Allowed = true
		d.Reason = "idempotent publish"
		return d
	}
	d.Reason = "transition rejected"
	return d
}
func lifecycleFields(d LifecycleDecision) map[string]string {
	return map[string]string{"package": d.PackageID, "from": string(d.From), "to": string(d.To), "allowed": fmt.Sprint(d.Allowed), "reason": d.Reason, "at": d.At.UTC().Format(time.RFC3339Nano)}
}
func lifecyclePublicStatus(status domain.PackageStatus) string {
	switch status {
	case domain.PackageDraft:
		return "草稿"
	case domain.PackagePending:
		return "待审批"
	case domain.PackagePublished:
		return "已发布"
	case domain.PackageRevoked:
		return "已撤回"
	default:
		return "已过期"
	}
}
func lifecycleNeedsApproval(from, to domain.PackageStatus) bool {
	return from == domain.PackageDraft && to == domain.PackagePublished
}
func lifecycleActionLabel(to domain.PackageStatus) string { return strings.ToUpper(string(to)) }
func lifecycleTerminal(status domain.PackageStatus) bool {
	return status == domain.PackageRevoked || status == domain.PackageExpired
}
func lifecycleChanged(d LifecycleDecision) bool { return d.From != d.To }
func lifecycleRequiresReason(d LifecycleDecision) bool {
	return d.To == domain.PackageRevoked || !d.Allowed
}
