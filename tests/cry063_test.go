package tests

import (
	"context"
	"errors"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/platform"
	"example.com/cry063/offlinepack/internal/repository"
	"example.com/cry063/offlinepack/internal/service"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func seeded(t *testing.T) (*repository.MemoryStore, *service.ClaimService) {
	t.Helper()
	store := repository.NewMemoryStore()
	if err := platform.Seed(context.Background(), store); err != nil {
		t.Fatal(err)
	}
	return store, &service.ClaimService{Store: store}
}

func TestConcurrentClaimReservesOnce(t *testing.T) {
	store, claims := seeded(t)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = claims.Claim(context.Background(), service.ClaimInput{UserID: "learner", VersionID: "version-demo", IdempotencyKey: domain.Digest("learner", "version-demo")})
		}()
	}
	wg.Wait()
	snap, _ := store.Snapshot(context.Background())
	if len(snap.Claims) != 1 {
		t.Fatalf("claims=%d", len(snap.Claims))
	}
	if snap.Quotas["learner"].ReservedBytes != 1024 {
		t.Fatalf("reserved=%d", snap.Quotas["learner"].ReservedBytes)
	}
}

func TestCancelledDownloadDoesNotVerify(t *testing.T) {
	store, claims := seeded(t)
	c, err := claims.Claim(context.Background(), service.ClaimInput{UserID: "learner", VersionID: "version-demo"})
	if err != nil {
		t.Fatal(err)
	}
	worker := service.NewDownloadWorker(store, platform.LocalDownloadAdapter{Delay: 100 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = worker.RunOne(ctx, "worker-1", c.ID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestAudienceGrantBlocksWrongUser(t *testing.T) {
	store, _ := seeded(t)
	access := service.NewAccessService(store)
	grant, err := access.Grant(context.Background(), "admin", domain.AccessGrant{UserID: "sales", PackageID: "pack-demo", Audience: "all", Role: domain.RoleLearner})
	if err != nil {
		t.Fatal(err)
	}
	if err := access.Authorize(context.Background(), "sales", "pack-demo", "claim"); err != nil {
		t.Fatal(err)
	}
	if err := access.Authorize(context.Background(), "visitor", "pack-demo", "claim"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err=%v", err)
	}
	if _, err := access.Revoke(context.Background(), "admin", grant.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRetentionRevokesExpiredClaims(t *testing.T) {
	store, claims := seeded(t)
	c, err := claims.Claim(context.Background(), service.ClaimInput{UserID: "learner", VersionID: "version-demo"})
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := store.Snapshot(context.Background())
	v := snap.Versions["version-demo"]
	past := time.Now().Add(-time.Hour)
	v.ExpiresAt = &past
	tx := repository.Begin(snap)
	tx.State().Versions[v.ID] = v
	if err := store.Commit(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	s := &service.RetentionService{Store: store}
	if n, err := s.Sweep(context.Background(), "system"); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if token, _ := claims.Token(context.Background(), "learner", c.ID); token != "" {
		t.Fatal("revoked token still available")
	}
}

func TestCleanupPreviewCanRestore(t *testing.T) {
	store, claims := seeded(t)
	c, err := claims.Claim(context.Background(), service.ClaimInput{UserID: "learner", VersionID: "version-demo"})
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := store.Snapshot(context.Background())
	if _, err = claims.Verify(context.Background(), "learner", c.ID, snap.Versions["version-demo"].SHA256); err != nil {
		t.Fatal(err)
	}
	quota := &service.QuotaService{Store: store}
	plan, err := quota.Preview(context.Background(), "learner", 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("items=%d", len(plan.Items))
	}
	if err = quota.SavePlan(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	if _, err = quota.Confirm(context.Background(), "learner", plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = quota.Restore(context.Background(), "learner", plan.Items[0].CacheID); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrityFailureIsVisible(t *testing.T) {
	_, claims := seeded(t)
	c, err := claims.Claim(context.Background(), service.ClaimInput{UserID: "learner", VersionID: "version-demo"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := claims.Verify(context.Background(), "learner", c.ID, "wrong")
	if !errors.Is(err, domain.ErrIntegrity) || got.Status != domain.ClaimCorrupt {
		t.Fatalf("status=%s err=%v", got.Status, err)
	}
}

func TestPackageStateMachineRejectsInvalidTransition(t *testing.T) {
	store, _ := seeded(t)
	catalog := &service.CatalogService{Store: store, Validate: service.NewValidator()}
	if _, err := catalog.Publish(context.Background(), "admin", "pack-demo"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("err=%v", err)
	}
	p, err := catalog.Revoke(context.Background(), "admin", "pack-demo")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != domain.PackageRevoked {
		t.Fatalf("status=%s", p.Status)
	}
}

func TestFileStoreRejectsTraversalAndHashes(t *testing.T) {
	f := platform.NewFileStore(t.TempDir(), 1024)
	if _, _, _, err := f.Save(context.Background(), "../secret", strings.NewReader("x")); err == nil {
		t.Fatal("traversal accepted")
	}
	path, n, digest, err := f.Save(context.Background(), "lesson.txt", strings.NewReader("lesson"))
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 || path == "" || digest == "" {
		t.Fatal("bad file result")
	}
	_ = io.EOF
}

func TestBackoffCapsAndLeaseIsExclusive(t *testing.T) {
	if domain.Backoff(20) != 2*time.Minute {
		t.Fatal("backoff not capped")
	}
	worker := service.NewDownloadWorker(repository.NewMemoryStore(), platform.LocalDownloadAdapter{})
	first, err := worker.AcquireForTest("claim", "one", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = worker.AcquireForTest("claim", "two", time.Minute); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("lease was not exclusive")
	}
	worker.ReleaseForTest("claim", first.ID)
}

func TestAuditMasksToken(t *testing.T) {
	store, _ := seeded(t)
	events, err := (&service.AuditService{Store: store}).List(context.Background(), "admin", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		for key, value := range event.Metadata {
			if strings.Contains(key, "token") && value != "***" {
				t.Fatal("token leaked")
			}
		}
	}
}
