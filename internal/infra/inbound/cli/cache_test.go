package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/application/mockapplication"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/inbound/cli"
)

func Test_CacheListCommand_Execute(t *testing.T) {
	t.Run("should list each thing the cache holds with its size, then the total", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockCacheService(mockCtrl)
		mockedService.EXPECT().List().Return(domain.CacheListing{Entries: []domain.CacheEntry{
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 600 * 1024 * 1024},
			{Kind: domain.CacheKindMapRegionIndex, Name: "Geofabrik", Files: 1, Bytes: 2048},
			{Kind: domain.CacheKindOverpassAnswers, Name: "overpass-*.json", Files: 3, Bytes: 300},
		}}, nil)
		cmd := cli.NewCacheListCommand(mockedService, "/home/wali/.sobrevoo/cache")
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(nil)

		// when
		err := cmd.Execute()

		// then
		require.NoError(t, err)
		assert.Equal(t, "Cache: /home/wali/.sobrevoo/cache\n"+
			"OpenStreetMap extract: nordeste, 600.0 MiB\n"+
			"OpenStreetMap region index: Geofabrik, 2.0 KiB\n"+
			"Overpass answers (no longer used): overpass-*.json, 300 B (3 files)\n"+
			"Total: 600.0 MiB in 5 files\n", out.String())
	})

	t.Run("should say the cache is empty", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockCacheService(mockCtrl)
		mockedService.EXPECT().List().Return(domain.CacheListing{}, nil)
		cmd := cli.NewCacheListCommand(mockedService, "/c")
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(nil)

		// when
		err := cmd.Execute()

		// then
		require.NoError(t, err)
		assert.Equal(t, "Cache: /c\nThe cache is empty.\n", out.String())
	})

	t.Run("should return a usage error for an argument", func(t *testing.T) {
		// given
		cmd := cli.NewCacheListCommand(nil, "/c")
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"extra"})

		// when
		err := cmd.Execute()

		// then
		assert.Equal(t, 2, cli.ExitCode(err))
	})
}

func Test_CacheClearCommand_Execute(t *testing.T) {
	t.Run("should refuse without --confirm, with its own exit code", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockCacheService(mockCtrl)
		mockedService.EXPECT().Clear(false).Return(domain.CacheListing{},
			fmt.Errorf("%w: 2 files would be deleted", domain.ErrCacheClearNotConfirmed))
		cmd := cli.NewCacheClearCommand(mockedService)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs(nil)

		// when
		err := cmd.Execute()

		// then
		require.Error(t, err)
		assert.Equal(t, 66, cli.ExitCode(err))
	})

	t.Run("should say how much was deleted with --confirm", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockCacheService(mockCtrl)
		mockedService.EXPECT().Clear(true).Return(domain.CacheListing{Entries: []domain.CacheEntry{
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 1024 * 1024},
		}}, nil)
		cmd := cli.NewCacheClearCommand(mockedService)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"--confirm"})

		// when
		err := cmd.Execute()

		// then
		require.NoError(t, err)
		assert.Equal(t, "Cleared the cache: 1 file deleted, 1.0 MiB freed.\n", out.String())
	})

	t.Run("should pass on a failure to clear", func(t *testing.T) {
		// given
		wantErr := errors.New("permission denied")
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockCacheService(mockCtrl)
		mockedService.EXPECT().Clear(true).Return(domain.CacheListing{}, wantErr)
		cmd := cli.NewCacheClearCommand(mockedService)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"--confirm"})

		// when
		err := cmd.Execute()

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}
