package service

import (
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"sort"
	"time"
)

type RetentionDecision struct {
	VersionID    string
	PackageID    string
	Expire       bool
	RevokeClaims []string
	Reason       string
	At           time.Time
}

func decideRetention(version domain.PackageVersion, claims map[string]domain.Claim, now time.Time) RetentionDecision {
	d := RetentionDecision{VersionID: version.ID, PackageID: version.PackageID, At: now}
	if version.ExpiresAt == nil {
		d.Reason = "no deadline"
		return d
	}
	if now.Before(*version.ExpiresAt) {
		d.Reason = "within retention"
		return d
	}
	d.Expire = true
	d.Reason = "retention deadline"
	for id, claim := range claims {
		if claim.PackageVersionID == version.ID && claim.Status != domain.ClaimRevoked {
			d.RevokeClaims = append(d.RevokeClaims, id)
		}
	}
	sort.Strings(d.RevokeClaims)
	return d
}
func retentionDecisionFields(d RetentionDecision) map[string]string {
	return map[string]string{"version": d.VersionID, "package": d.PackageID, "expire": fmt.Sprint(d.Expire), "claim_count": fmt.Sprint(len(d.RevokeClaims)), "reason": d.Reason, "at": d.At.UTC().Format(time.RFC3339Nano)}
}
func claimNeedsRevocation(c domain.Claim, versionID string) bool {
	return c.PackageVersionID == versionID && c.Status != domain.ClaimRevoked && c.Token != ""
}
func expireVersion(v domain.PackageVersion, now time.Time) domain.PackageVersion {
	v.Status = domain.VersionWithdrawn
	v.Revision++
	return v
}
func revokeClaim(c domain.Claim, now time.Time) domain.Claim {
	c.Status = domain.ClaimRevoked
	c.Token = ""
	c.UpdatedAt = now
	c.Revision++
	return c
}
func retentionHasClaims(d RetentionDecision) bool { return len(d.RevokeClaims) > 0 }
func retentionDeadline(v domain.PackageVersion) time.Time {
	if v.ExpiresAt == nil {
		return time.Time{}
	}
	return v.ExpiresAt.UTC()
}
