package domain

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/cache_repository.go -package mockdomain . CacheRepository

import "sort"

// CacheRepository is the cache of what "geodata build" downloads and may
// reuse on a later build — the OpenStreetMap extracts above all, hundreds
// of megabytes each — kept apart from the registered data files, so
// clearing one never touches the other. Implemented by
// internal/infra/outbound/cachedir.
type CacheRepository interface {
	// List returns what the cache holds, one entry per thing a user would
	// recognize (an extract, the region index, the answers of a source no
	// longer used), in no promised order. A missing cache is empty, not an
	// error.
	List() ([]CacheEntry, error)

	// Clear deletes everything the cache holds. It never touches a
	// registered data file, nor the registry.
	Clear() error
}

// CacheKind is what an entry of the cache is, in the words "cache list"
// shows.
type CacheKind string

const (
	CacheKindMapExtract      CacheKind = "OpenStreetMap extract"
	CacheKindMapRegionIndex  CacheKind = "OpenStreetMap region index"
	CacheKindPartialDownload CacheKind = "unfinished download"
	CacheKindOverpassAnswers CacheKind = "Overpass answers (no longer used)"
	CacheKindOther           CacheKind = "other files"
)

// cacheKindOrder is the order a listing shows the kinds in: the large,
// useful things first.
var cacheKindOrder = map[CacheKind]int{
	CacheKindMapExtract:      0,
	CacheKindPartialDownload: 1,
	CacheKindMapRegionIndex:  2,
	CacheKindOverpassAnswers: 3,
	CacheKindOther:           4,
}

// CacheEntry is one thing the cache holds: what it is, its name (the
// region of an extract, a file name), how many files it is made of and how
// many bytes they take.
type CacheEntry struct {
	Kind  CacheKind
	Name  string
	Files int
	Bytes int64
}

// CacheListing is everything the cache holds, in the order it is shown.
type CacheListing struct {
	Entries []CacheEntry
}

// NewCacheListing puts entries in the order a listing shows them: by kind,
// the extracts first, then by name.
func NewCacheListing(entries []CacheEntry) CacheListing {
	sorted := append([]CacheEntry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := cacheKindRank(sorted[i].Kind), cacheKindRank(sorted[j].Kind)
		if a != b {
			return a < b
		}
		return sorted[i].Name < sorted[j].Name
	})
	return CacheListing{Entries: sorted}
}

func cacheKindRank(kind CacheKind) int {
	if rank, ok := cacheKindOrder[kind]; ok {
		return rank
	}
	return len(cacheKindOrder)
}

// TotalBytes is how many bytes the whole cache takes.
func (l CacheListing) TotalBytes() int64 {
	var total int64
	for _, entry := range l.Entries {
		total += entry.Bytes
	}
	return total
}

// FileCount is how many files the whole cache holds.
func (l CacheListing) FileCount() int {
	var total int
	for _, entry := range l.Entries {
		total += entry.Files
	}
	return total
}
