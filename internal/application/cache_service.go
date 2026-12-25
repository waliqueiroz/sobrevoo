package application

//go:generate go run go.uber.org/mock/mockgen -destination mockapplication/cache_service.go -package mockapplication . CacheService

import (
	"fmt"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// CacheService is the service layer for the cache of what "geodata build"
// downloads (019-osm-extract-and-cleanup): showing what it holds and
// clearing it. The cache is kept apart from the registered data files, so
// neither operation ever touches the registry or a registered file.
type CacheService interface {
	// List returns what the cache holds, in the order it is shown.
	List() (domain.CacheListing, error)

	// Clear deletes everything the cache holds and returns what it held.
	// Without confirmed, nothing is deleted: it reports, via
	// ErrCacheClearNotConfirmed, how much would be.
	Clear(confirmed bool) (domain.CacheListing, error)
}

type cacheService struct {
	cacheRepository domain.CacheRepository
}

// NewCacheService creates a CacheService backed by the given cache.
func NewCacheService(cacheRepository domain.CacheRepository) CacheService {
	return &cacheService{cacheRepository: cacheRepository}
}

func (s *cacheService) List() (domain.CacheListing, error) {
	entries, err := s.cacheRepository.List()
	if err != nil {
		return domain.CacheListing{}, err
	}
	return domain.NewCacheListing(entries), nil
}

func (s *cacheService) Clear(confirmed bool) (domain.CacheListing, error) {
	listing, err := s.List()
	if err != nil {
		return domain.CacheListing{}, err
	}
	if !confirmed {
		return listing, fmt.Errorf("%w: %d files (%d bytes) would be deleted; re-run with --confirm",
			domain.ErrCacheClearNotConfirmed, listing.FileCount(), listing.TotalBytes())
	}
	if err := s.cacheRepository.Clear(); err != nil {
		return domain.CacheListing{}, err
	}
	return listing, nil
}
