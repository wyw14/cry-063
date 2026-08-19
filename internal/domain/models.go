package domain

import "time"

type PackageStatus string

const (
	PackageDraft     PackageStatus = "draft"
	PackagePending   PackageStatus = "pending_approval"
	PackagePublished PackageStatus = "published"
	PackageRevoked   PackageStatus = "revoked"
	PackageExpired   PackageStatus = "expired"
)

type VersionStatus string

const (
	VersionBuilding  VersionStatus = "building"
	VersionReady     VersionStatus = "ready"
	VersionPublished VersionStatus = "published"
	VersionWithdrawn VersionStatus = "withdrawn"
)

type ClaimStatus string

const (
	ClaimQueued      ClaimStatus = "queued"
	ClaimDownloading ClaimStatus = "downloading"
	ClaimVerified    ClaimStatus = "verified"
	ClaimCorrupt     ClaimStatus = "corrupt"
	ClaimFailed      ClaimStatus = "failed"
	ClaimRevoked     ClaimStatus = "revoked"
)

type Course struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Audience      string    `json:"audience"`
	RetentionDays int       `json:"retention_days"`
	CreatedAt     time.Time `json:"created_at"`
}

type Package struct {
	ID               string        `json:"id"`
	CourseID         string        `json:"course_id"`
	Title            string        `json:"title"`
	Audience         string        `json:"audience"`
	Status           PackageStatus `json:"status"`
	QuotaBytes       int64         `json:"quota_bytes"`
	RetentionDays    int           `json:"retention_days"`
	CurrentVersionID string        `json:"current_version_id"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
	Revision         int64         `json:"revision"`
}

type PackageVersion struct {
	ID          string            `json:"id"`
	PackageID   string            `json:"package_id"`
	Version     string            `json:"version"`
	SizeBytes   int64             `json:"size_bytes"`
	SHA256      string            `json:"sha256"`
	Manifest    map[string]string `json:"manifest"`
	Status      VersionStatus     `json:"status"`
	ReplacesID  string            `json:"replaces_id,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	PublishedAt *time.Time        `json:"published_at,omitempty"`
	ExpiresAt   *time.Time        `json:"expires_at,omitempty"`
	Revision    int64             `json:"revision"`
}

type BuildTask struct {
	ID               string     `json:"id"`
	PackageVersionID string     `json:"package_version_id"`
	Status           string     `json:"status"`
	IdempotencyKey   string     `json:"idempotency_key"`
	Files            int        `json:"files"`
	Bytes            int64      `json:"bytes"`
	Error            string     `json:"error,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
}

type Claim struct {
	ID               string      `json:"id"`
	UserID           string      `json:"user_id"`
	PackageVersionID string      `json:"package_version_id"`
	Status           ClaimStatus `json:"status"`
	BytesUsed        int64       `json:"bytes_used"`
	Attempts         int         `json:"attempts"`
	Token            string      `json:"token"`
	ExpectedSHA256   string      `json:"expected_sha256"`
	ObservedSHA256   string      `json:"observed_sha256,omitempty"`
	Error            string      `json:"error,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	Revision         int64       `json:"revision"`
}

type CacheEntry struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	ClaimID          string     `json:"claim_id"`
	PackageVersionID string     `json:"package_version_id"`
	SizeBytes        int64      `json:"size_bytes"`
	Status           string     `json:"status"`
	Pinned           bool       `json:"pinned"`
	LastAccessedAt   time.Time  `json:"last_accessed_at"`
	DeletedAt        *time.Time `json:"deleted_at,omitempty"`
	RestoreUntil     *time.Time `json:"restore_until,omitempty"`
	Revision         int64      `json:"revision"`
}

type Quota struct {
	UserID        string `json:"user_id"`
	LimitBytes    int64  `json:"limit_bytes"`
	UsedBytes     int64  `json:"used_bytes"`
	ReservedBytes int64  `json:"reserved_bytes"`
	Revision      int64  `json:"revision"`
}

type CleanupItem struct {
	CacheID          string    `json:"cache_id"`
	PackageVersionID string    `json:"package_version_id"`
	SizeBytes        int64     `json:"size_bytes"`
	Reason           string    `json:"reason"`
	RestorableUntil  time.Time `json:"restorable_until"`
}

type CleanupPlan struct {
	ID          string        `json:"id"`
	UserID      string        `json:"user_id"`
	Items       []CleanupItem `json:"items"`
	BytesToFree int64         `json:"bytes_to_free"`
	ExpiresAt   time.Time     `json:"expires_at"`
	Confirmed   bool          `json:"confirmed"`
}

type AuditEvent struct {
	ID        string            `json:"id"`
	ActorID   string            `json:"actor_id"`
	Action    string            `json:"action"`
	TargetID  string            `json:"target_id"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

type Page[T any] struct {
	Items    []T `json:"items"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
}
