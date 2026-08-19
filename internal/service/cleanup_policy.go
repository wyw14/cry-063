package service

import (
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"sort"
	"time"
)

type CleanupImpact struct {
	UserID          string
	Items           []domain.CleanupItem
	Bytes           int64
	EarliestRestore time.Time
	Pinned          int
}

func summarizeCleanup(user string, entries []domain.CacheEntry, now time.Time) CleanupImpact {
	impact := CleanupImpact{UserID: user}
	for _, entry := range entries {
		if entry.Pinned {
			impact.Pinned++
			continue
		}
		until := now.Add(24 * time.Hour)
		item := domain.CleanupItem{CacheID: entry.ID, PackageVersionID: entry.PackageVersionID, SizeBytes: entry.SizeBytes, Reason: "space pressure", RestorableUntil: until}
		impact.Items = append(impact.Items, item)
		impact.Bytes += entry.SizeBytes
		if impact.EarliestRestore.IsZero() || until.Before(impact.EarliestRestore) {
			impact.EarliestRestore = until
		}
	}
	sort.Slice(impact.Items, func(i, j int) bool { return impact.Items[i].SizeBytes > impact.Items[j].SizeBytes })
	return impact
}
func impactFields(i CleanupImpact) map[string]string {
	return map[string]string{"user": i.UserID, "items": fmt.Sprint(len(i.Items)), "bytes": fmt.Sprint(i.Bytes), "pinned": fmt.Sprint(i.Pinned), "restore_until": i.EarliestRestore.UTC().Format(time.RFC3339Nano)}
}
func restoreAllowed(entry domain.CacheEntry, now time.Time) bool {
	return entry.DeletedAt != nil && entry.RestoreUntil != nil && now.Before(*entry.RestoreUntil)
}
func applyTombstone(entry domain.CacheEntry, until, timeNow time.Time) domain.CacheEntry {
	entry.DeletedAt = &timeNow
	entry.RestoreUntil = &until
	entry.Status = "deleted"
	entry.Revision++
	return entry
}
func clearTombstone(entry domain.CacheEntry) domain.CacheEntry {
	entry.DeletedAt = nil
	entry.RestoreUntil = nil
	entry.Status = "ready"
	entry.Revision++
	return entry
}
func cleanupIsEmpty(i CleanupImpact) bool { return len(i.Items) == 0 }
