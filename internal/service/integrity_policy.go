package service

import (
	"crypto/subtle"
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"strings"
	"time"
)

type IntegrityDecision struct {
	ClaimID   string
	Expected  string
	Observed  string
	Match     bool
	Status    domain.ClaimStatus
	Retry     bool
	Reason    string
	CheckedAt time.Time
}

func compareIntegrity(c domain.Claim, observed string, now time.Time) IntegrityDecision {
	expected := strings.ToLower(strings.TrimSpace(c.ExpectedSHA256))
	actual := strings.ToLower(strings.TrimSpace(observed))
	match := len(expected) == len(actual) && subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
	d := IntegrityDecision{ClaimID: c.ID, Expected: expected, Observed: actual, Match: match, CheckedAt: now, Status: domain.ClaimVerified}
	if !match {
		d.Status = domain.ClaimCorrupt
		d.Retry = true
		d.Reason = "digest mismatch"
	}
	return d
}
func integrityFields(d IntegrityDecision) map[string]string {
	return map[string]string{"claim": d.ClaimID, "match": fmt.Sprint(d.Match), "status": string(d.Status), "retry": fmt.Sprint(d.Retry), "reason": d.Reason, "checked_at": d.CheckedAt.UTC().Format(time.RFC3339Nano)}
}
func applyIntegrity(c domain.Claim, d IntegrityDecision) domain.Claim {
	c.ObservedSHA256 = d.Observed
	c.Status = d.Status
	c.UpdatedAt = d.CheckedAt
	c.Revision++
	if !d.Match {
		c.Error = domain.ErrIntegrity.Error()
	} else {
		c.Error = ""
	}
	return c
}
func integrityRetryLimit(c domain.Claim) bool {
	return c.Attempts < 4 && c.Status == domain.ClaimCorrupt
}
func integrityStateLabel(d IntegrityDecision) string {
	if d.Match {
		return "verified"
	}
	if d.Retry {
		return "retry"
	}
	return "failed"
}
func integrityHasEvidence(d IntegrityDecision) bool { return d.Expected != "" && d.Observed != "" }
func integrityElapsed(d IntegrityDecision, now time.Time) time.Duration {
	if d.CheckedAt.IsZero() {
		return 0
	}
	return now.Sub(d.CheckedAt)
}
func integrityNeedsAudit(d IntegrityDecision) bool {
	return !d.Match || d.Status == domain.ClaimCorrupt
}
func integrityCanonical(value string) string { return strings.ToLower(strings.TrimSpace(value)) }
func integrityMessage(d IntegrityDecision) string {
	if d.Match {
		return "package digest accepted"
	}
	return "package digest rejected"
}
