package cachedir_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/cachedir"
)

func write(t *testing.T, path string, size int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, make([]byte, size), 0o644))
}

func Test_Repository_List(t *testing.T) {
	t.Run("should say what each file of the cache is", func(t *testing.T) {
		// given
		directory := t.TempDir()
		write(t, filepath.Join(directory, "geofabrik", "nordeste.osm.pbf"), 400)
		write(t, filepath.Join(directory, "geofabrik", "sul.osm.pbf.part"), 30)
		write(t, filepath.Join(directory, "geofabrik", "index-v1.json"), 20)
		write(t, filepath.Join(directory, "geofabrik", "stray.tmp"), 1)
		write(t, filepath.Join(directory, "overpass-v2-aaaa.json"), 5)
		write(t, filepath.Join(directory, "overpass-v2-bbbb.json"), 6)
		write(t, filepath.Join(directory, "gdal", "tmp", "x.tif"), 7)

		// when
		entries, err := cachedir.New(directory).List()

		// then
		require.NoError(t, err)
		assert.ElementsMatch(t, []domain.CacheEntry{
			{Kind: domain.CacheKindMapExtract, Name: "nordeste", Files: 1, Bytes: 400},
			{Kind: domain.CacheKindPartialDownload, Name: "sul", Files: 1, Bytes: 30},
			{Kind: domain.CacheKindMapRegionIndex, Name: "Geofabrik", Files: 1, Bytes: 20},
			{Kind: domain.CacheKindOverpassAnswers, Name: "overpass-*.json", Files: 2, Bytes: 11},
			{Kind: domain.CacheKindOther, Name: "temporary and unknown files", Files: 2, Bytes: 8},
		}, entries)
	})

	t.Run("should see a missing cache as empty", func(t *testing.T) {
		// given
		directory := filepath.Join(t.TempDir(), "never-made")

		// when
		entries, err := cachedir.New(directory).List()

		// then
		require.NoError(t, err)
		assert.Empty(t, entries)
	})
}

func Test_Repository_Clear(t *testing.T) {
	t.Run("should delete everything under the cache directory and keep the directory", func(t *testing.T) {
		// given
		directory := t.TempDir()
		write(t, filepath.Join(directory, "geofabrik", "nordeste.osm.pbf"), 400)
		write(t, filepath.Join(directory, "overpass-v2-aaaa.json"), 5)

		// when
		err := cachedir.New(directory).Clear()

		// then
		require.NoError(t, err)
		assert.DirExists(t, directory)
		left, err := os.ReadDir(directory)
		require.NoError(t, err)
		assert.Empty(t, left)
	})

	t.Run("should never touch what is beside the cache directory", func(t *testing.T) {
		// given
		home := t.TempDir()
		directory := filepath.Join(home, "cache")
		write(t, filepath.Join(directory, "geofabrik", "nordeste.osm.pbf"), 1)
		data := filepath.Join(home, "data", "itaquara.mbtiles")
		write(t, data, 1)

		// when
		err := cachedir.New(directory).Clear()

		// then
		require.NoError(t, err)
		assert.FileExists(t, data)
	})

	t.Run("should accept a missing cache", func(t *testing.T) {
		// given
		directory := filepath.Join(t.TempDir(), "never-made")

		// when
		err := cachedir.New(directory).Clear()

		// then
		assert.NoError(t, err)
	})

	t.Run("should refuse to clear an empty directory name", func(t *testing.T) {
		// given/when
		err := cachedir.New("").Clear()

		// then
		assert.Error(t, err)
	})
}
