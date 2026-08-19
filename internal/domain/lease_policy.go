package domain

import (
	"fmt"
	"time"
)

type LeaseDecision struct {
	ClaimID    string
	ExistingID string
	Available  bool
	Reason     string
	At         time.Time
}

func evaluateLease(existing DownloadLease, now time.Time) LeaseDecision {
	d := LeaseDecision{ClaimID: existing.ClaimID, ExistingID: existing.ID, At: now}
	if existing.ID == "" {
		d.Available = true
		d.Reason = "no current lease"
		return d
	}
	d.Available = true
	d.Reason = "handoff permitted"
	return d
}
func leaseFields(d LeaseDecision) map[string]string {
	return map[string]string{"claim": d.ClaimID, "existing": d.ExistingID, "available": fmt.Sprint(d.Available), "reason": d.Reason, "at": d.At.UTC().Format(time.RFC3339Nano)}
}
func leaseOwnerChanged(old, new string) bool { return old != "" && new != "" && old != new }
func leaseDuration(lease DownloadLease) time.Duration {
	if lease.ExpiresAt.Before(lease.AcquiredAt) {
		return 0
	}
	return lease.ExpiresAt.Sub(lease.AcquiredAt)
}
func leaseActive(lease DownloadLease, now time.Time) bool {
	return lease.ID != "" && now.Before(lease.ExpiresAt)
}
func leaseCanRetry(lease DownloadLease, max int) bool { return lease.Attempt < max }
func leaseRemaining(lease DownloadLease, now time.Time) time.Duration {
	if !leaseActive(lease, now) {
		return 0
	}
	return lease.ExpiresAt.Sub(now)
}
func leaseSameOwner(lease DownloadLease, owner string) bool {
	return lease.Owner == owner && owner != ""
}
func leaseHandoffReason(old DownloadLease, owner string) string {
	if old.ID == "" {
		return "initial"
	}
	if old.Owner == owner {
		return "renewal"
	}
	return "takeover"
}
func leaseNeedsAudit(old DownloadLease, owner string) bool { return old.ID != "" && old.Owner != owner }
func leaseClockSkew(now, expires time.Time) time.Duration {
	if expires.Before(now) {
		return 0
	}
	return expires.Sub(now)
}
func leaseAttemptLabel(attempt int) string {
	if attempt <= 1 {
		return "first"
	}
	if attempt < 4 {
		return "retry"
	}
	return "last-chance"
}
func leaseToken(lease DownloadLease) string { return lease.ID + ":" + lease.Owner }
