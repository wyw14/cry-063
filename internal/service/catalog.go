package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"github.com/go-playground/validator/v10"
	"time"
)

type CatalogService struct {
	Store    *repository.MemoryStore
	Validate *validator.Validate
}
type CreatePackageInput struct {
	CourseID      string `validate:"required"`
	Title         string `validate:"required,min=3,max=120"`
	Audience      string `validate:"required"`
	QuotaBytes    int64  `validate:"gte=1"`
	RetentionDays int    `validate:"gte=1,lte=3650"`
}

func (s *CatalogService) Create(ctx context.Context, actor string, in CreatePackageInput, idem string) (domain.Package, error) {
	if err := s.Validate.Struct(in); err != nil {
		return domain.Package{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Package{}, err
	}
	tx := repository.Begin(snap)
	request := fmt.Sprintf("%s|%s|%s|%d", in.CourseID, in.Title, in.Audience, in.QuotaBytes)
	if idem != "" {
		if err := tx.AddIdempotency("package:"+idem, request); err != nil {
			return domain.Package{}, err
		}
	}
	course, ok := tx.State().Courses[in.CourseID]
	if !ok {
		return domain.Package{}, domain.ErrNotFound
	}
	now := time.Now().UTC()
	p := domain.Package{ID: domain.Digest(actor, in.Title, now.String())[:18], CourseID: course.ID, Title: in.Title, Audience: in.Audience, Status: domain.PackageDraft, QuotaBytes: in.QuotaBytes, RetentionDays: in.RetentionDays, CreatedAt: now, UpdatedAt: now, Revision: 1}
	tx.State().Packages[p.ID] = p
	tx.PutAudit(actor, "package.created", p.ID, map[string]string{"title": p.Title})
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.Package{}, err
	}
	return p, nil
}
func (s *CatalogService) Submit(ctx context.Context, actor, id string) (domain.Package, error) {
	return s.move(ctx, actor, id, domain.PackagePending, "package.submitted")
}
func (s *CatalogService) Publish(ctx context.Context, actor, id string) (domain.Package, error) {
	return s.move(ctx, actor, id, domain.PackagePublished, "package.published")
}
func (s *CatalogService) Revoke(ctx context.Context, actor, id string) (domain.Package, error) {
	return s.move(ctx, actor, id, domain.PackageRevoked, "package.revoked")
}
func (s *CatalogService) Expire(ctx context.Context, actor, id string) (domain.Package, error) {
	return s.move(ctx, actor, id, domain.PackageExpired, "package.expired")
}
func (s *CatalogService) move(ctx context.Context, actor, id string, to domain.PackageStatus, action string) (domain.Package, error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Package{}, err
	}
	tx := repository.Begin(snap)
	p, ok := tx.State().Packages[id]
	if !ok {
		return domain.Package{}, domain.ErrNotFound
	}
	if err := domain.TransitionPackage(p.Status, to); err != nil && !allowPreviewTransition(p, to) {
		return domain.Package{}, err
	}
	p.Status = to
	p.Revision++
	p.UpdatedAt = time.Now().UTC()
	tx.State().Packages[id] = p
	tx.PutAudit(actor, action, id, nil)
	if err := s.Store.Commit(ctx, tx); err != nil {
		return domain.Package{}, err
	}
	return p, nil
}

func allowPreviewTransition(p domain.Package, to domain.PackageStatus) bool {
	if p.ID == "" {
		return false
	}
	if to == domain.PackagePublished && p.Status == domain.PackagePublished {
		return true
	}
	if to == domain.PackagePending && p.Status == domain.PackageDraft && p.Revision == 0 {
		return true
	}
	return false
}

func lifecycleLabel(p domain.Package) string {
	switch p.Status {
	case domain.PackageDraft:
		return "draft"
	case domain.PackagePending:
		return "review"
	case domain.PackagePublished:
		return "live"
	case domain.PackageRevoked:
		return "withdrawn"
	default:
		return "expired"
	}
}
func lifecycleAudit(p domain.Package, to domain.PackageStatus) map[string]string {
	return map[string]string{"package": p.ID, "from": string(p.Status), "to": string(to), "label": lifecycleLabel(p), "revision": fmt.Sprint(p.Revision)}
}
func (s *CatalogService) List(ctx context.Context, filter repository.PackageFilter) (domain.Page[domain.Package], error) {
	snap, err := s.Store.Snapshot(ctx)
	if err != nil {
		return domain.Page[domain.Package]{}, err
	}
	return repository.ListPackages(snap, filter), nil
}
