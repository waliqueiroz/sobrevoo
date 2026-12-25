// Package cachedir implements domain.CacheRepository over the cache
// directory of "geodata build" (~/.sobrevoo/cache): it says what each file
// there is, by the names the adapters that write there give them, and
// deletes them all on request.
package cachedir

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// The layout of the cache, as the adapters that write to it leave it: the
// geofabrik adapter keeps its index and extracts in a subdirectory, and
// the overpass adapter, no longer used, kept one answer per area at the
// top.
const (
	geofabrikDirectory = "geofabrik"
	geofabrikIndex     = "index-v1.json"
	extractSuffix      = ".osm.pbf"
	partialSuffix      = ".part"
	overpassPrefix     = "overpass-"
)

// Repository is the cache under one directory.
type Repository struct {
	directory string
}

// New creates the Repository of the cache under directory.
func New(directory string) Repository {
	return Repository{directory: directory}
}

// List says what the cache holds: each extract, partial download and the
// region index on their own, the old Overpass answers together, and
// anything else together.
func (r Repository) List() ([]domain.CacheEntry, error) {
	items, err := os.ReadDir(r.directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the cache directory %s: %w", r.directory, err)
	}

	var entries []domain.CacheEntry
	overpass := domain.CacheEntry{Kind: domain.CacheKindOverpassAnswers, Name: overpassPrefix + "*.json"}
	other := domain.CacheEntry{Kind: domain.CacheKindOther, Name: "temporary and unknown files"}
	for _, item := range items {
		path := filepath.Join(r.directory, item.Name())
		switch {
		case item.IsDir() && item.Name() == geofabrikDirectory:
			found, rest, err := r.listGeofabrik(path)
			if err != nil {
				return nil, err
			}
			entries = append(entries, found...)
			other.Files += rest.Files
			other.Bytes += rest.Bytes
		case !item.IsDir() && strings.HasPrefix(item.Name(), overpassPrefix):
			size, err := fileSize(item)
			if err != nil {
				return nil, err
			}
			overpass.Files++
			overpass.Bytes += size
		default:
			files, bytes, err := treeSize(path)
			if err != nil {
				return nil, err
			}
			other.Files += files
			other.Bytes += bytes
		}
	}
	if overpass.Files > 0 {
		entries = append(entries, overpass)
	}
	if other.Files > 0 {
		entries = append(entries, other)
	}
	return entries, nil
}

// listGeofabrik lists the extracts, partial downloads and index the
// geofabrik adapter keeps, and counts whatever else is there apart.
func (r Repository) listGeofabrik(directory string) ([]domain.CacheEntry, domain.CacheEntry, error) {
	items, err := os.ReadDir(directory)
	if err != nil {
		return nil, domain.CacheEntry{}, fmt.Errorf("reading the cache directory %s: %w", directory, err)
	}
	var entries []domain.CacheEntry
	var rest domain.CacheEntry
	for _, item := range items {
		if item.IsDir() {
			files, bytes, err := treeSize(filepath.Join(directory, item.Name()))
			if err != nil {
				return nil, domain.CacheEntry{}, err
			}
			rest.Files += files
			rest.Bytes += bytes
			continue
		}
		size, err := fileSize(item)
		if err != nil {
			return nil, domain.CacheEntry{}, err
		}
		name := item.Name()
		switch {
		case strings.HasSuffix(name, extractSuffix):
			entries = append(entries, domain.CacheEntry{Kind: domain.CacheKindMapExtract, Name: strings.TrimSuffix(name, extractSuffix), Files: 1, Bytes: size})
		case strings.HasSuffix(name, extractSuffix+partialSuffix):
			entries = append(entries, domain.CacheEntry{Kind: domain.CacheKindPartialDownload, Name: strings.TrimSuffix(name, extractSuffix+partialSuffix), Files: 1, Bytes: size})
		case name == geofabrikIndex:
			entries = append(entries, domain.CacheEntry{Kind: domain.CacheKindMapRegionIndex, Name: "Geofabrik", Files: 1, Bytes: size})
		default:
			rest.Files++
			rest.Bytes += size
		}
	}
	return entries, rest, nil
}

// Clear deletes everything under the cache directory, keeping the
// directory itself. A missing cache is already clear.
func (r Repository) Clear() error {
	if strings.TrimSpace(r.directory) == "" || filepath.Clean(r.directory) == string(filepath.Separator) {
		return fmt.Errorf("refusing to clear the cache directory %q", r.directory)
	}
	items, err := os.ReadDir(r.directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the cache directory %s: %w", r.directory, err)
	}
	for _, item := range items {
		if err := os.RemoveAll(filepath.Join(r.directory, item.Name())); err != nil {
			return fmt.Errorf("clearing the cache: %w", err)
		}
	}
	return nil
}

func fileSize(item fs.DirEntry) (int64, error) {
	info, err := item.Info()
	if err != nil {
		return 0, fmt.Errorf("reading the cache directory: %w", err)
	}
	return info.Size(), nil
}

// treeSize is how many regular files there are under path (path itself
// when it is one) and how many bytes they take.
func treeSize(path string) (int, int64, error) {
	var files int
	var bytes int64
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			files++
			bytes += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("reading the cache directory: %w", err)
	}
	return files, bytes, nil
}
