package repository

import (
	"example.com/cry063/offlinepack/internal/domain"
	"sort"
	"strings"
)

type PackageFilter struct {
	Query    string
	Status   domain.PackageStatus
	Audience string
	Page     int
	PageSize int
}

func ListPackages(s *Snapshot, f PackageFilter) domain.Page[domain.Package] {
	items := make([]domain.Package, 0, len(s.Packages))
	q := strings.ToLower(strings.TrimSpace(f.Query))
	for _, p := range s.Packages {
		if q != "" && !strings.Contains(strings.ToLower(p.Title), q) {
			continue
		}
		if f.Status != "" && p.Status != f.Status {
			continue
		}
		if f.Audience != "" && p.Audience != f.Audience {
			continue
		}
		items = append(items, p)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	return paginate(items, f.Page, f.PageSize)
}
func paginate[T any](items []T, page, size int) domain.Page[T] {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total := len(items)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	return domain.Page[T]{Items: items[start:end], Page: page, PageSize: size, Total: total}
}
func CacheForUser(s *Snapshot, user string) []domain.CacheEntry {
	out := []domain.CacheEntry{}
	for _, e := range s.Cache {
		if e.UserID == user && e.DeletedAt == nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAccessedAt.Before(out[j].LastAccessedAt) })
	return out
}
func ClaimsForUser(s *Snapshot, user string) []domain.Claim {
	out := []domain.Claim{}
	for _, c := range s.Claims {
		if c.UserID == user {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
