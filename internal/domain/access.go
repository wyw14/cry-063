package domain

import (
	"fmt"
	"strings"
	"time"
)

type Role string

const (
	RoleAdmin    Role = "admin"
	RoleAuthor   Role = "author"
	RoleApprover Role = "approver"
	RoleLearner  Role = "learner"
)

type AccessGrant struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	PackageID  string     `json:"package_id"`
	Audience   string     `json:"audience"`
	Role       Role       `json:"role"`
	ValidFrom  time.Time  `json:"valid_from"`
	ValidUntil *time.Time `json:"valid_until,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	Revision   int64      `json:"revision"`
}

type DownloadLease struct {
	ID         string    `json:"id"`
	ClaimID    string    `json:"claim_id"`
	Owner      string    `json:"owner"`
	AcquiredAt time.Time `json:"acquired_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Attempt    int       `json:"attempt"`
}

type Notification struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Topic     string     `json:"topic"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (g AccessGrant) Active(now time.Time) bool {
	if g.RevokedAt != nil || now.Before(g.ValidFrom) {
		return false
	}
	return g.ValidUntil == nil || now.Before(*g.ValidUntil)
}

func (g AccessGrant) Allows(p Package, action string, now time.Time) error {
	if !g.Active(now) {
		return ErrForbidden
	}
	if g.PackageID != "" && g.PackageID != p.ID {
		return ErrForbidden
	}
	if g.Audience != "" && g.Audience != "all" && g.Audience != p.Audience {
		return ErrForbidden
	}
	switch strings.ToLower(action) {
	case "read", "claim":
		return nil
	case "build":
		if g.Role == RoleAuthor || g.Role == RoleAdmin {
			return nil
		}
	case "approve", "publish", "revoke":
		if g.Role == RoleApprover || g.Role == RoleAdmin {
			return nil
		}
	case "audit":
		if g.Role == RoleAdmin {
			return nil
		}
	default:
		return fmt.Errorf("%w: unknown action %s", ErrValidation, action)
	}
	return ErrForbidden
}

func LeaseAvailable(existing DownloadLease, now time.Time) bool {
	return existing.ID == "" || !now.Before(existing.ExpiresAt)
}

func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		return time.Second
	}
	if attempt > 8 {
		attempt = 8
	}
	delay := time.Second << (attempt - 1)
	if delay > 2*time.Minute {
		return 2 * time.Minute
	}
	return delay
}
