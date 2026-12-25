package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

func Test_NewGeoDataSource(t *testing.T) {
	t.Run("should build a source from the name, path and what the inspector discovered, stamped with the current time", func(t *testing.T) {
		// given
		inspected := domain.InspectedGeoData{
			Format:      domain.DataFormatMBTiles,
			Type:        domain.DataTypeBaseMap,
			BoundingBox: domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20},
		}
		before := time.Now()

		// when
		source := domain.NewGeoDataSource("europa-central-mapa", "/data/mapa.mbtiles", inspected)

		// then
		after := time.Now()
		assert.Equal(t, "europa-central-mapa", source.Name)
		assert.Equal(t, "/data/mapa.mbtiles", source.Path)
		assert.Equal(t, domain.DataTypeBaseMap, source.Type)
		assert.Equal(t, domain.DataFormatMBTiles, source.Format)
		assert.Equal(t, inspected.BoundingBox, source.BoundingBox)
		assert.False(t, source.RegisteredAt.Before(before))
		assert.False(t, source.RegisteredAt.After(after))
	})
}

func Test_GeoDataSource_FileDeletion(t *testing.T) {
	const dataDirectory = "/home/wali/.sobrevoo/data"
	built := domain.GeoDataSource{Name: "itaquara", Path: "/home/wali/.sobrevoo/data/itaquara.mbtiles"}

	t.Run("should allow deleting a file inside the data directory no other source uses", func(t *testing.T) {
		// given/when
		deletable, kept := built.FileDeletion(dataDirectory, []domain.GeoDataSource{built})

		// then
		assert.True(t, deletable)
		assert.Empty(t, kept)
	})

	t.Run("should keep a file outside the data directory", func(t *testing.T) {
		// given
		mine := domain.GeoDataSource{Name: "meu", Path: "/home/wali/mapas/meu.mbtiles"}

		// when
		deletable, kept := mine.FileDeletion(dataDirectory, nil)

		// then
		assert.False(t, deletable)
		assert.Equal(t, domain.FileKeptOutsideDataDirectory, kept)
	})

	t.Run("should keep a file whose path only climbs out of the data directory", func(t *testing.T) {
		// given
		sneaky := domain.GeoDataSource{Name: "fora", Path: "/home/wali/.sobrevoo/data/../registry.json"}

		// when
		deletable, kept := sneaky.FileDeletion(dataDirectory, nil)

		// then
		assert.False(t, deletable)
		assert.Equal(t, domain.FileKeptOutsideDataDirectory, kept)
	})

	t.Run("should keep a file in a directory that only starts with the data directory's name", func(t *testing.T) {
		// given
		beside := domain.GeoDataSource{Name: "ao-lado", Path: "/home/wali/.sobrevoo/data-old/x.mbtiles"}

		// when
		deletable, _ := beside.FileDeletion(dataDirectory, nil)

		// then
		assert.False(t, deletable)
	})

	t.Run("should keep a relative path, never taken to be inside the data directory", func(t *testing.T) {
		// given
		relative := domain.GeoDataSource{Name: "rel", Path: "itaquara.mbtiles"}

		// when
		deletable, kept := relative.FileDeletion(dataDirectory, nil)

		// then
		assert.False(t, deletable)
		assert.Equal(t, domain.FileKeptOutsideDataDirectory, kept)
	})

	t.Run("should keep everything when no data directory is known", func(t *testing.T) {
		// given/when
		deletable, _ := built.FileDeletion("", nil)

		// then
		assert.False(t, deletable)
	})

	t.Run("should keep a file another registered source still uses", func(t *testing.T) {
		// given
		alias := domain.GeoDataSource{Name: "de-novo", Path: "/home/wali/.sobrevoo/data/./itaquara.mbtiles"}

		// when
		deletable, kept := built.FileDeletion(dataDirectory, []domain.GeoDataSource{built, alias})

		// then
		assert.False(t, deletable)
		assert.Equal(t, `it is still registered as "de-novo"`, kept)
	})
}
