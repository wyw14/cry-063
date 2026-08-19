package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"time"
)

type VersionService struct{ Store *repository.MemoryStore }
type BuildInput struct {
	PackageID  string
	Version    string
	Manifest   map[string]string
	SizeBytes  int64
	SHA256     string
	ReplacesID string
}

func (s *VersionService) StartBuild(ctx context.Context, actor string, in BuildInput, idem string) (domain.PackageVersion, domain.BuildTask, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.PackageVersion{}, domain.BuildTask{}, err
	}
	tx := repository.Begin(snap)
	p, ok := tx.State().Packages[in.PackageID]
	if !ok {
		return domain.PackageVersion{}, domain.BuildTask{}, domain.ErrNotFound
	}
	if in.Version == "" || in.SizeBytes < 1 {
		return domain.PackageVersion{}, domain.BuildTask{}, fmt.Errorf("%w: version and size are required", domain.ErrValidation)
	}
	if idem != "" {
		if err := tx.AddIdempotency("build:"+idem, fmt.Sprintf("%s|%s|%d", in.PackageID, in.Version, in.SizeBytes)); err != nil {
			return domain.PackageVersion{}, domain.BuildTask{}, err
		}
	}
	for _, v := range tx.State().Versions {
		if v.PackageID == p.ID && v.Version == in.Version {
			return v, tx.State().Builds["build:"+v.ID], nil
		}
	}
	now := time.Now().UTC()
	v := domain.PackageVersion{ID: domain.Digest(in.PackageID, in.Version, now.String())[:18], PackageID: p.ID, Version: in.Version, SizeBytes: in.SizeBytes, SHA256: in.SHA256, Manifest: in.Manifest, Status: domain.VersionBuilding, ReplacesID: in.ReplacesID, CreatedAt: now, Revision: 1}
	b := domain.BuildTask{ID: "build:" + v.ID, PackageVersionID: v.ID, Status: "queued", IdempotencyKey: idem, Files: len(in.Manifest), Bytes: in.SizeBytes, CreatedAt: now}
	tx.State().Versions[v.ID] = v
	tx.State().Builds[b.ID] = b
	tx.PutAudit(actor, "version.build.started", v.ID, map[string]string{"package": p.ID})
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.PackageVersion{}, domain.BuildTask{}, err
	}
	return v, b, nil
}
func (s *VersionService) CompleteBuild(ctx context.Context, actor, versionID string) (domain.PackageVersion, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.PackageVersion{}, err
	}
	tx := repository.Begin(snap)
	v, ok := tx.State().Versions[versionID]
	if !ok {
		return domain.PackageVersion{}, domain.ErrNotFound
	}
	if err := domain.TransitionVersion(v.Status, domain.VersionReady); err != nil {
		return domain.PackageVersion{}, err
	}
	now := time.Now().UTC()
	v.Status = domain.VersionReady
	v.Revision++
	tx.State().Versions[v.ID] = v
	b := tx.State().Builds["build:"+v.ID]
	b.Status = "ready"
	b.FinishedAt = &now
	tx.State().Builds[b.ID] = b
	tx.PutAudit(actor, "version.build.completed", v.ID, nil)
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.PackageVersion{}, err
	}
	return v, nil
}
func (s *VersionService) Publish(ctx context.Context, actor, versionID string) (domain.PackageVersion, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.PackageVersion{}, err
	}
	tx := repository.Begin(snap)
	v, ok := tx.State().Versions[versionID]
	if !ok {
		return domain.PackageVersion{}, domain.ErrNotFound
	}
	p, ok := tx.State().Packages[v.PackageID]
	if !ok {
		return domain.PackageVersion{}, domain.ErrNotFound
	}
	if err := domain.TransitionVersion(v.Status, domain.VersionPublished); err != nil {
		return domain.PackageVersion{}, err
	}
	if p.Status != domain.PackagePublished {
		return domain.PackageVersion{}, fmt.Errorf("%w: package must be published", domain.ErrConflict)
	}
	now := time.Now().UTC()
	expires := now.Add(time.Duration(p.RetentionDays) * 24 * time.Hour)
	v.Status = domain.VersionPublished
	v.PublishedAt = &now
	v.ExpiresAt = &expires
	v.Revision++
	tx.State().Versions[v.ID] = v
	p.CurrentVersionID = v.ID
	p.Revision++
	p.UpdatedAt = now
	tx.State().Packages[p.ID] = p
	tx.PutAudit(actor, "version.published", v.ID, nil)
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.PackageVersion{}, err
	}
	return v, nil
}
