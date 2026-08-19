package platform

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"time"
)

func Seed(ctx context.Context, store *repository.MemoryStore) error {
	snap, err := store.Snapshot(ctx)
	if err != nil {
		return err
	}
	tx := repository.Begin(snap)
	now := time.Now().UTC()
	course := domain.Course{ID: "course-safety", Title: "现场安全入门", Audience: "all", RetentionDays: 180, CreatedAt: now}
	tx.State().Courses[course.ID] = course
	p := domain.Package{ID: "pack-demo", CourseID: course.ID, Title: course.Title, Audience: course.Audience, Status: domain.PackagePublished, QuotaBytes: 8 << 20, RetentionDays: course.RetentionDays, CreatedAt: now, UpdatedAt: now, Revision: 1}
	tx.State().Packages[p.ID] = p
	published := now.Add(180 * 24 * time.Hour)
	v := domain.PackageVersion{ID: "version-demo", PackageID: p.ID, Version: "2026.1", SizeBytes: 1024, SHA256: domain.Digest("course-safety", "2026.1"), Manifest: map[string]string{"intro.pdf": "sha256:demo"}, Status: domain.VersionPublished, PublishedAt: &now, ExpiresAt: &published, Revision: 1}
	tx.State().Versions[v.ID] = v
	p.CurrentVersionID = v.ID
	tx.State().Packages[p.ID] = p
	tx.State().Quotas["admin"] = domain.Quota{UserID: "admin", LimitBytes: 32 << 20}
	tx.PutAudit("system", "seed", p.ID, nil)
	return store.Commit(ctx, tx)
}
