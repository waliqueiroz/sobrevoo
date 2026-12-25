package application_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/mockdomain"
)

var cachedEntries = []domain.CacheEntry{
	{Kind: domain.CacheKindOther, Name: "temporary", Files: 2, Bytes: 10},
	{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 400},
}

func Test_cacheService_List(t *testing.T) {
	t.Run("should list what the cache holds, the extracts first", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockCacheRepository(mockCtrl)
		repository.EXPECT().List().Return(cachedEntries, nil)
		service := application.NewCacheService(repository)

		// when
		listing, err := service.List()

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.NewCacheListing(cachedEntries), listing)
		assert.Equal(t, "nordeste", listing.Entries[0].Name)
	})

	t.Run("should pass on a failure to read the cache", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockCacheRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, wantErr)
		service := application.NewCacheService(repository)

		// when
		_, err := service.List()

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}

func Test_cacheService_Clear(t *testing.T) {
	t.Run("should refuse without deleting anything when not confirmed, saying how much would go", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockCacheRepository(mockCtrl)
		repository.EXPECT().List().Return(cachedEntries, nil)
		repository.EXPECT().Clear().Times(0)
		service := application.NewCacheService(repository)

		// when
		_, err := service.Clear(false)

		// then
		assert.ErrorIs(t, err, domain.ErrCacheClearNotConfirmed)
		assert.ErrorContains(t, err, "3 files (410 bytes) would be deleted")
	})

	t.Run("should delete everything when confirmed and say what it held", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockCacheRepository(mockCtrl)
		gomock.InOrder(
			repository.EXPECT().List().Return(cachedEntries, nil),
			repository.EXPECT().Clear().Return(nil),
		)
		service := application.NewCacheService(repository)

		// when
		cleared, err := service.Clear(true)

		// then
		require.NoError(t, err)
		assert.Equal(t, int64(410), cleared.TotalBytes())
	})

	t.Run("should pass on a failure to clear", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockCacheRepository(mockCtrl)
		repository.EXPECT().List().Return(cachedEntries, nil)
		repository.EXPECT().Clear().Return(wantErr)
		service := application.NewCacheService(repository)

		// when
		_, err := service.Clear(true)

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}
