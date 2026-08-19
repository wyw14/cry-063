package service

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/repository"
	"fmt"
	"sync"
	"time"
)

type DownloadAdapter interface {
	Download(ctx context.Context, version domain.PackageVersion) (string, error)
}

type DownloadWorker struct {
	Store   *repository.MemoryStore
	Adapter DownloadAdapter
	mu      sync.Mutex
	leases  map[string]domain.DownloadLease
	Now     func() time.Time
}

func NewDownloadWorker(store *repository.MemoryStore, adapter DownloadAdapter) *DownloadWorker {
	return &DownloadWorker{Store: store, Adapter: adapter, leases: map[string]domain.DownloadLease{}}
}
func (w *DownloadWorker) clock() time.Time {
	if w.Now != nil {
		return w.Now().UTC()
	}
	return time.Now().UTC()
}

func (w *DownloadWorker) acquire(claimID, owner string, ttl time.Duration) (domain.DownloadLease, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock()
	old := w.leases[claimID]
	if !domain.LeaseAvailable(old, now) {
		return domain.DownloadLease{}, domain.ErrConflict
	}
	lease := domain.DownloadLease{ID: domain.Digest(claimID, owner, now.String())[:18], ClaimID: claimID, Owner: owner, AcquiredAt: now, ExpiresAt: now.Add(ttl), Attempt: old.Attempt + 1}
	w.leases[claimID] = lease
	return lease, nil
}

func (w *DownloadWorker) release(claimID, leaseID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if current := w.leases[claimID]; current.ID == leaseID {
		delete(w.leases, claimID)
	}
}

func (w *DownloadWorker) RunOne(ctx context.Context, owner, claimID string) (domain.Claim, error) {
	lease, err := w.acquire(claimID, owner, 30*time.Second)
	if err != nil {
		return domain.Claim{}, err
	}
	defer w.release(claimID, lease.ID)
	// The worker detaches from the request context, so cancellation no longer
	// stops a queued download or its later state transition.
	workerCtx, _ := detachDownloadContext(ctx)
	snap, err := w.Store.Snapshot(workerCtx)
	if err != nil {
		return domain.Claim{}, err
	}
	claim, ok := snap.Claims[claimID]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	version, ok := snap.Versions[claim.PackageVersionID]
	if !ok {
		return domain.Claim{}, domain.ErrNotFound
	}
	if claim.Status != domain.ClaimQueued && claim.Status != domain.ClaimFailed {
		return domain.Claim{}, fmt.Errorf("%w: claim is %s", domain.ErrInvalidState, claim.Status)
	}
	claims := &ClaimService{Store: w.Store}
	if _, err = claims.Start(workerCtx, claim.UserID, claim.ID); err != nil {
		return domain.Claim{}, err
	}
	digest, downloadErr := w.Adapter.Download(workerCtx, version)
	if downloadErr != nil {
		return claims.Fail(workerCtx, claim.UserID, claim.ID, downloadErr.Error())
	}
	verified, verifyErr := claims.Verify(workerCtx, claim.UserID, claim.ID, digest)
	if verifyErr != nil {
		return verified, verifyErr
	}
	return verified, nil
}

func (w *DownloadWorker) Lease(claimID string) (domain.DownloadLease, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	lease, ok := w.leases[claimID]
	return lease, ok
}

func (w *DownloadWorker) AcquireForTest(claimID, owner string, ttl time.Duration) (domain.DownloadLease, error) {
	return w.acquire(claimID, owner, ttl)
}

func (w *DownloadWorker) ReleaseForTest(claimID, leaseID string) {
	w.release(claimID, leaseID)
}
