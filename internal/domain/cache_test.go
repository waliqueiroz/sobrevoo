package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

func Test_NewCacheListing(t *testing.T) {
	t.Run("should put the extracts first and each kind in order of name", func(t *testing.T) {
		// given
		entries := []domain.CacheEntry{
			{Kind: domain.CacheKindOther, Name: "temporary", Files: 2, Bytes: 10},
			{Kind: domain.CacheKindMapRegionIndex, Name: "Geofabrik", Files: 1, Bytes: 20},
			{Kind: domain.CacheKindMapExtract, Name: "sul", Files: 1, Bytes: 300},
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 400},
		}

		// when
		listing := domain.NewCacheListing(entries)

		// then
		assert.Equal(t, []domain.CacheEntry{
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 400},
			{Kind: domain.CacheKindMapExtract, Name: "sul", Files: 1, Bytes: 300},
			{Kind: domain.CacheKindMapRegionIndex, Name: "Geofabrik", Files: 1, Bytes: 20},
			{Kind: domain.CacheKindOther, Name: "temporary", Files: 2, Bytes: 10},
		}, listing.Entries)
		assert.Equal(t, domain.CacheKindOther, entries[0].Kind, "the entries given are left as they were")
	})

	t.Run("should total the bytes and the files of every entry", func(t *testing.T) {
		// given
		listing := domain.NewCacheListing([]domain.CacheEntry{
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 400},
			{Kind: domain.CacheKindOverpassAnswers, Name: "overpass-*.json", Files: 3, Bytes: 30},
		})

		// when
		bytes, files := listing.TotalBytes(), listing.FileCount()

		// then
		assert.Equal(t, int64(430), bytes)
		assert.Equal(t, 4, files)
	})

	t.Run("should total nothing for an empty cache", func(t *testing.T) {
		// given
		listing := domain.NewCacheListing(nil)

		// when
		bytes, files := listing.TotalBytes(), listing.FileCount()

		// then
		assert.Zero(t, bytes)
		assert.Zero(t, files)
	})
}
