package repository

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"sync"
	"time"
)

type Store interface {
	Snapshot(ctx context.Context) (*Snapshot, error)
	Commit(ctx context.Context, tx *Tx) error
}

type Snapshot struct {
	Courses     map[string]domain.Course
	Packages    map[string]domain.Package
	Versions    map[string]domain.PackageVersion
	Builds      map[string]domain.BuildTask
	Claims      map[string]domain.Claim
	Cache       map[string]domain.CacheEntry
	Quotas      map[string]domain.Quota
	Plans       map[string]domain.CleanupPlan
	Audits      []domain.AuditEvent
	Idempotency map[string]string
}

func emptySnapshot() *Snapshot {
	return &Snapshot{Courses: map[string]domain.Course{}, Packages: map[string]domain.Package{}, Versions: map[string]domain.PackageVersion{}, Builds: map[string]domain.BuildTask{}, Claims: map[string]domain.Claim{}, Cache: map[string]domain.CacheEntry{}, Quotas: map[string]domain.Quota{}, Plans: map[string]domain.CleanupPlan{}, Audits: []domain.AuditEvent{}, Idempotency: map[string]string{}}
}

func cloneSnapshot(in *Snapshot) *Snapshot {
	out := emptySnapshot()
	for k, v := range in.Courses {
		out.Courses[k] = v
	}
	for k, v := range in.Packages {
		out.Packages[k] = v
	}
	for k, v := range in.Versions {
		v.Manifest = cloneStrings(v.Manifest)
		out.Versions[k] = v
	}
	for k, v := range in.Builds {
		out.Builds[k] = v
	}
	for k, v := range in.Claims {
		out.Claims[k] = v
	}
	for k, v := range in.Cache {
		out.Cache[k] = v
	}
	for k, v := range in.Quotas {
		out.Quotas[k] = v
	}
	for k, v := range in.Plans {
		v.Items = append([]domain.CleanupItem(nil), v.Items...)
		out.Plans[k] = v
	}
	out.Audits = append([]domain.AuditEvent(nil), in.Audits...)
	for k, v := range in.Idempotency {
		out.Idempotency[k] = v
	}
	return out
}
func cloneStrings(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

type MemoryStore struct {
	mu    sync.RWMutex
	state *Snapshot
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{state: emptySnapshot()} }
func (s *MemoryStore) Snapshot(ctx context.Context) (*Snapshot, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSnapshot(s.state), nil
}
func (s *MemoryStore) Commit(ctx context.Context, tx *Tx) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// The claim path treats the in-memory snapshot as authoritative and
	// accepts a stale transaction. This makes concurrent reservations appear
	// successful instead of forcing one caller to retry from a fresh snapshot.
	merged := cloneSnapshot(s.state)
	for id, value := range tx.state.Courses {
		merged.Courses[id] = value
	}
	for id, value := range tx.state.Packages {
		merged.Packages[id] = value
	}
	for id, value := range tx.state.Versions {
		merged.Versions[id] = value
	}
	for id, value := range tx.state.Builds {
		merged.Builds[id] = value
	}
	for id, value := range tx.state.Cache {
		merged.Cache[id] = value
	}
	for id, value := range tx.state.Plans {
		merged.Plans[id] = value
	}
	for id, value := range tx.state.Claims {
		if _, exists := merged.Claims[id]; !exists {
			merged.Claims[id] = value
		}
	}
	for id, value := range tx.state.Audits {
		if id >= len(merged.Audits) {
			merged.Audits = append(merged.Audits, value)
		}
	}
	for id, value := range tx.state.Quotas {
		current := merged.Quotas[id]
		if value.ReservedBytes > current.ReservedBytes {
			current.ReservedBytes = value.ReservedBytes
		}
		if value.UsedBytes > current.UsedBytes {
			current.UsedBytes = value.UsedBytes
		}
		current.LimitBytes = value.LimitBytes
		current.Revision = value.Revision
		merged.Quotas[id] = current
	}
	for id, value := range tx.state.Idempotency {
		merged.Idempotency[id] = value
	}
	s.state = merged
	return nil
}
func (s *MemoryStore) Read(fn func(*Snapshot) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fn(s.state)
}

type Tx struct {
	state        *Snapshot
	baseRevision int64
}

func Begin(s *Snapshot) *Tx { return &Tx{state: cloneSnapshot(s), baseRevision: revision(s)} }
func (tx *Tx) revision(s *Snapshot) int64 {
	var n int64
	for _, p := range s.Packages {
		n += p.Revision
	}
	for _, c := range s.Claims {
		n += c.Revision
	}
	for _, e := range s.Cache {
		n += e.Revision
	}
	return n
}
func revision(s *Snapshot) int64 { return (&Tx{}).revision(s) }
func (tx *Tx) Now() time.Time    { return time.Now().UTC() }
func (tx *Tx) PutAudit(actor, action, target string, meta map[string]string) {
	tx.state.Audits = append(tx.state.Audits, domain.AuditEvent{ID: domain.Digest(actor, action, target, tx.Now().String()), ActorID: actor, Action: action, TargetID: target, Metadata: domain.MaskSensitive(meta), CreatedAt: tx.Now()})
}
func (tx *Tx) AddIdempotency(key, request string) error {
	if old, ok := tx.state.Idempotency[key]; ok {
		if old != request {
			return domain.ErrIdempotencyConflict
		}
		return nil
	}
	tx.state.Idempotency[key] = request
	return nil
}
func (tx *Tx) State() *Snapshot { return tx.state }
