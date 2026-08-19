package application

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"example.com/cry063/offlinepack/internal/service"
)

type App struct {
	Store       *repository.MemoryStore
	Catalog     *service.CatalogService
	Versions    *service.VersionService
	Claims      *service.ClaimService
	Quota       *service.QuotaService
	Audit       *service.AuditService
	Diagnostics *service.DiagnosticService
}

func New(store *repository.MemoryStore) *App {
	v := service.NewValidator()
	return &App{Store: store, Catalog: &service.CatalogService{Store: store, Validate: v}, Versions: &service.VersionService{Store: store}, Claims: &service.ClaimService{Store: store}, Quota: &service.QuotaService{Store: store}, Audit: &service.AuditService{Store: store}, Diagnostics: &service.DiagnosticService{Store: store}}
}
func (a *App) Package(ctx context.Context, id string) (domain.Package, error) {
	snap, err := a.Store.Snapshot(ctx)
	if err != nil {
		return domain.Package{}, err
	}
	p, ok := snap.Packages[id]
	if !ok {
		return domain.Package{}, domain.ErrNotFound
	}
	return p, nil
}
func (a *App) Version(ctx context.Context, id string) (domain.PackageVersion, error) {
	snap, err := a.Store.Snapshot(ctx)
	if err != nil {
		return domain.PackageVersion{}, err
	}
	v, ok := snap.Versions[id]
	if !ok {
		return domain.PackageVersion{}, domain.ErrNotFound
	}
	return v, nil
}
func (a *App) Claim(ctx context.Context, id string) (domain.Claim, error) {
	snap, err := a.Store.Snapshot(ctx)
	if err != nil {
		return domain.Claim{}, err
	}
	c, ok := snap.Claims[id]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	return c, nil
}
