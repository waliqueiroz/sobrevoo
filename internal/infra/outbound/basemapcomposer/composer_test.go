package basemapcomposer

import (
	"context"
	"database/sql"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// testArea is a small area around Itaquara, Bahia: at level 17 it spans a
// handful of tiles.
var testArea = domain.BoundingBox{
	MinLatitude: -13.46, MaxLatitude: -13.445,
	MinLongitude: -39.95, MaxLongitude: -39.93,
}

// baseImage writes a solid-color PNG of the canvas size and returns its
// path. The canvas is fine enough for the test area — about 1.1 m/px —
// that the composed map carries every level up to 17.
func baseImage(t *testing.T, fill color.NRGBA) string {
	t.Helper()
	return baseImageSized(t, fill, 2048, 1536)
}

// baseImageSized is baseImage with the canvas size given, for a canvas
// coarser than the one a build of the test area would warp.
func baseImageSized(t *testing.T, fill color.NRGBA, width, height int) string {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.Set(x, y, fill)
		}
	}
	path := filepath.Join(t.TempDir(), "base.png")
	file, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, png.Encode(file, canvas))
	require.NoError(t, file.Close())
	return path
}

// testFeatures are a road across the middle, a body of water in the
// south-west, a river and a named village in the center.
func testFeatures() []domain.VectorFeature {
	return []domain.VectorFeature{
		{
			Kind:  domain.FeatureKindRoad,
			Class: "primary",
			Points: []domain.Coordinate{
				{Latitude: -13.4525, Longitude: -39.951},
				{Latitude: -13.4525, Longitude: -39.929},
			},
		},
		{
			Kind:   domain.FeatureKindWater,
			Class:  "water",
			Closed: true,
			Points: []domain.Coordinate{
				{Latitude: -13.459, Longitude: -39.949},
				{Latitude: -13.459, Longitude: -39.944},
				{Latitude: -13.455, Longitude: -39.944},
				{Latitude: -13.455, Longitude: -39.949},
				{Latitude: -13.459, Longitude: -39.949},
			},
		},
		{
			Kind:  domain.FeatureKindWater,
			Class: "river",
			Points: []domain.Coordinate{
				{Latitude: -13.446, Longitude: -39.936},
				{Latitude: -13.459, Longitude: -39.935},
			},
		},
		{
			Kind:   domain.FeatureKindPlace,
			Class:  "village",
			Name:   "Itaquara",
			Points: []domain.Coordinate{{Latitude: -13.4525, Longitude: -39.94}},
		},
	}
}

func composeRequest(base, destination string, style domain.BuildStyle) domain.ComposeRequest {
	return domain.ComposeRequest{
		BaseImagePath: base,
		Area:          testArea,
		Style:         style,
		Labels:        domain.LabelModePlaces,
		Features:      testFeatures(),
		Destination:   destination,
		Name:          "itaquara",
		Attribution:   "Contains modified Copernicus Sentinel data 2026; © OpenStreetMap contributors",
	}
}

// openMBTiles opens a composed base map for reading.
func openMBTiles(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func metadata(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT name, value FROM metadata`)
	require.NoError(t, err)
	defer rows.Close()
	found := make(map[string]string)
	for rows.Next() {
		var name, value string
		require.NoError(t, rows.Scan(&name, &value))
		found[name] = value
	}
	require.NoError(t, rows.Err())
	return found
}

// tilePixels decodes every tile of one level and returns their pixels.
func tilePixels(t *testing.T, db *sql.DB, zoom int) []color.NRGBA {
	t.Helper()
	rows, err := db.Query(`SELECT tile_data FROM tiles WHERE zoom_level = ?`, zoom)
	require.NoError(t, err)
	defer rows.Close()

	var pixels []color.NRGBA
	for rows.Next() {
		var data []byte
		require.NoError(t, rows.Scan(&data))
		tile, err := png.Decode(strings.NewReader(string(data)))
		require.NoError(t, err)
		assert.Equal(t, image.Rect(0, 0, 256, 256), tile.Bounds())
		for y := 0; y < 256; y++ {
			for x := 0; x < 256; x++ {
				pixels = append(pixels, color.NRGBAModel.Convert(tile.At(x, y)).(color.NRGBA))
			}
		}
	}
	require.NoError(t, rows.Err())
	require.NotEmpty(t, pixels)
	return pixels
}

func hasPixel(pixels []color.NRGBA, matches func(color.NRGBA) bool) bool {
	for _, pixel := range pixels {
		if matches(pixel) {
			return true
		}
	}
	return false
}

func Test_Composer_Compose(t *testing.T) {
	t.Run("should draw the features over the imagery and write the MBTiles", func(t *testing.T) {
		// given a green canvas, as satellite imagery of fields would be
		base := baseImage(t, color.NRGBA{60, 120, 50, 255})
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")
		require.NoError(t, os.WriteFile(destination, []byte("previous"), 0o644))

		// when
		err := New().Compose(context.Background(),
			composeRequest(base, destination, domain.BuildStyleHybrid))

		// then
		require.NoError(t, err)
		db := openMBTiles(t, destination)

		found := metadata(t, db)
		assert.Equal(t, "itaquara", found["name"])
		assert.Equal(t, "png", found["format"])
		assert.Equal(t, "11", found["minzoom"])
		assert.Equal(t, "17", found["maxzoom"])
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026; © OpenStreetMap contributors",
			found["attribution"])

		// the declared bounds are the exact extent of the level-17 tiles,
		// and they contain the area
		bounds := strings.Split(found["bounds"], ",")
		require.Len(t, bounds, 4)
		extent := testArea.TileRange(17)[0].Bounds()
		for i, expected := range []float64{extent.MinLongitude, extent.MinLatitude, extent.MaxLongitude, extent.MaxLatitude} {
			actual, err := strconv.ParseFloat(bounds[i], 64)
			require.NoError(t, err)
			assert.InDelta(t, expected, actual, 1e-9)
		}
		assert.LessOrEqual(t, extent.MinLongitude, testArea.MinLongitude)
		assert.GreaterOrEqual(t, extent.MaxLongitude, testArea.MaxLongitude)

		// every level holds exactly the tiles covering the area, rows
		// counted from the south (TMS)
		for zoom := 11; zoom <= 17; zoom++ {
			tiles := testArea.TileRange(zoom)[0]
			var count int
			require.NoError(t, db.QueryRow(
				`SELECT COUNT(*) FROM tiles WHERE zoom_level = ?`, zoom).Scan(&count))
			assert.Equal(t, (tiles.MaxX-tiles.MinX+1)*(tiles.MaxY-tiles.MinY+1), count, "zoom %d", zoom)

			var minColumn, maxColumn, minRow, maxRow int
			require.NoError(t, db.QueryRow(
				`SELECT MIN(tile_column), MAX(tile_column), MIN(tile_row), MAX(tile_row)
				 FROM tiles WHERE zoom_level = ?`, zoom).
				Scan(&minColumn, &maxColumn, &minRow, &maxRow))
			assert.Equal(t, tiles.MinX, minColumn, "zoom %d", zoom)
			assert.Equal(t, tiles.MaxX, maxColumn, "zoom %d", zoom)
			assert.Equal(t, (1<<zoom)-1-tiles.MaxY, minRow, "zoom %d TMS row", zoom)
			assert.Equal(t, (1<<zoom)-1-tiles.MinY, maxRow, "zoom %d TMS row", zoom)
		}

		// the road, the water and the label halo are drawn at level 17
		pixels := tilePixels(t, db, 17)
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.R > 200 && p.G > 150 && p.B < 170
		}), "the primary road fill is drawn")
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.B > 180 && p.B > p.R+40
		}), "the water is drawn")
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.R < 80 && p.G < 80 && p.B < 80
		}), "the label halo is drawn")
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.R == 60 && p.G == 120 && p.B == 50
		}), "the imagery still shows where nothing was drawn")
	})

	t.Run("should tint the hillshade and draw opaque roads in the map style", func(t *testing.T) {
		// given a mid-gray hillshade
		base := baseImage(t, color.NRGBA{128, 128, 128, 255})
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")

		// when
		err := New().Compose(context.Background(),
			composeRequest(base, destination, domain.BuildStyleMap))

		// then the flat ground is the land color shaded by one half
		require.NoError(t, err)
		pixels := tilePixels(t, openMBTiles(t, destination), 17)
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.R > 175 && p.R < 200 && p.G > p.R && p.B < p.R
		}), "the hillshade is tinted as land")
		assert.True(t, hasPixel(pixels, func(p color.NRGBA) bool {
			return p.R > 230 && p.G > 180 && p.B < 140
		}), "the opaque primary road is drawn")
	})

	t.Run("should draw nothing over the imagery in the satellite style", func(t *testing.T) {
		// given
		base := baseImage(t, color.NRGBA{60, 120, 50, 255})
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")

		// when, with features handed over anyway
		err := New().Compose(context.Background(),
			composeRequest(base, destination, domain.BuildStyleSatellite))

		// then every pixel is the imagery
		require.NoError(t, err)
		different := 0
		for _, pixel := range tilePixels(t, openMBTiles(t, destination), 17) {
			if pixel != (color.NRGBA{60, 120, 50, 255}) {
				different++
			}
		}
		assert.Zero(t, different)
	})

	t.Run("should draw no label when labels are off", func(t *testing.T) {
		// given
		base := baseImage(t, color.NRGBA{60, 120, 50, 255})
		dir := t.TempDir()
		withLabels := filepath.Join(dir, "with.mbtiles")
		withoutLabels := filepath.Join(dir, "without.mbtiles")

		// when
		require.NoError(t, New().Compose(context.Background(),
			composeRequest(base, withLabels, domain.BuildStyleHybrid)))
		request := composeRequest(base, withoutLabels, domain.BuildStyleHybrid)
		request.Labels = domain.LabelModeNone
		require.NoError(t, New().Compose(context.Background(), request))

		// then the maps differ, and only the labeled one has the dark halo
		labeled := tilePixels(t, openMBTiles(t, withLabels), 17)
		unlabeled := tilePixels(t, openMBTiles(t, withoutLabels), 17)
		dark := func(p color.NRGBA) bool { return p.R < 80 && p.G < 80 && p.B < 80 }
		assert.True(t, hasPixel(labeled, dark))
		// the road casing is dark too, but translucent over green: it
		// never gets as dark as the label halo
		assert.False(t, hasPixel(unlabeled, func(p color.NRGBA) bool {
			return p.R < 60 && p.G < 60 && p.B < 60
		}))
	})

	t.Run("should stop at the zoom the canvas resolution is worth, not upscale into level 17", func(t *testing.T) {
		// given a canvas of about 4.3 m/px over the test area, as a large
		// area warped onto the capped canvas would be: level 16 tiles
		// (about 2.4 m/px) are already finer than the canvas
		base := baseImageSized(t, color.NRGBA{60, 120, 50, 255}, 512, 384)
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")

		// when
		err := New().Compose(context.Background(),
			composeRequest(base, destination, domain.BuildStyleHybrid))

		// then
		require.NoError(t, err)
		db := openMBTiles(t, destination)
		found := metadata(t, db)
		assert.Equal(t, "11", found["minzoom"])
		assert.Equal(t, "16", found["maxzoom"])

		var beyond int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM tiles WHERE zoom_level > 16`).Scan(&beyond))
		assert.Equal(t, 0, beyond, "no tile past the level the canvas is worth")

		// and the declared bounds are the extent of the level-16 tiles
		bounds := strings.Split(found["bounds"], ",")
		require.Len(t, bounds, 4)
		extent := testArea.TileRange(16)[0].Bounds()
		for i, expected := range []float64{extent.MinLongitude, extent.MinLatitude, extent.MaxLongitude, extent.MaxLatitude} {
			actual, err := strconv.ParseFloat(bounds[i], 64)
			require.NoError(t, err)
			assert.InDelta(t, expected, actual, 1e-9)
		}
	})

	t.Run("should keep the previous file when the base image cannot be read", func(t *testing.T) {
		// given
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")
		require.NoError(t, os.WriteFile(destination, []byte("previous"), 0o644))
		request := composeRequest(filepath.Join(t.TempDir(), "missing.png"), destination, domain.BuildStyleHybrid)

		// when
		err := New().Compose(context.Background(), request)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildFailed)
		content, readErr := os.ReadFile(destination)
		require.NoError(t, readErr)
		assert.Equal(t, "previous", string(content))
	})

	t.Run("should report the interruption when the context is cancelled", func(t *testing.T) {
		// given
		base := baseImage(t, color.NRGBA{60, 120, 50, 255})
		destination := filepath.Join(t.TempDir(), "itaquara.mbtiles")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		err := New().Compose(ctx, composeRequest(base, destination, domain.BuildStyleHybrid))

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
		assert.NoFileExists(t, destination)
	})
}

func Test_topZoom(t *testing.T) {
	t.Run("should reach level 17 for the usual 1.5 m/px canvas", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 17, topZoom(projection{resolution: 1.5}))
	})

	t.Run("should stop a level short for a canvas twice as coarse", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 16, topZoom(projection{resolution: 3}))
	})

	t.Run("should not go past level 17 for a finer canvas", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 17, topZoom(projection{resolution: 0.5}))
	})

	t.Run("should not go below level 11 for a very coarse canvas", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 11, topZoom(projection{resolution: 1000}))
	})
}

func Test_canvasOf(t *testing.T) {
	t.Run("should use an RGBA image anchored at the origin as it stands, without copying", func(t *testing.T) {
		// given
		decoded := image.NewRGBA(image.Rect(0, 0, 4, 3))

		// when
		canvas := canvasOf(decoded)

		// then
		assert.Same(t, decoded, canvas)
	})

	t.Run("should copy an image that is not RGBA into a fresh canvas", func(t *testing.T) {
		// given
		decoded := image.NewNRGBA(image.Rect(0, 0, 4, 3))
		decoded.SetNRGBA(1, 1, color.NRGBA{10, 20, 30, 255})

		// when
		canvas := canvasOf(decoded)

		// then
		assert.Equal(t, image.Rect(0, 0, 4, 3), canvas.Bounds())
		assert.Equal(t, color.RGBA{10, 20, 30, 255}, canvas.RGBAAt(1, 1))
	})

	t.Run("should copy an RGBA image anchored away from the origin", func(t *testing.T) {
		// given
		decoded := image.NewRGBA(image.Rect(2, 2, 6, 5))
		decoded.SetRGBA(3, 3, color.RGBA{10, 20, 30, 255})

		// when
		canvas := canvasOf(decoded)

		// then
		assert.NotSame(t, decoded, canvas)
		assert.Equal(t, image.Rect(0, 0, 4, 3), canvas.Bounds())
		assert.Equal(t, color.RGBA{10, 20, 30, 255}, canvas.RGBAAt(1, 1))
	})
}

func Test_pyramidLevel(t *testing.T) {
	t.Run("should sample the canvas itself for a tile no wider than a tile", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 0, pyramidLevel(200, 5))
	})

	t.Run("should sample a level no coarser than the tile, never rounding up", func(t *testing.T) {
		// given a tile box 2.9 tiles wide: level 1 pixels cover 2 canvas
		// pixels, level 2 would cover 4 — coarser than the tile's own
		// when / then
		assert.Equal(t, 1, pyramidLevel(2.9*tileSize, 5))
	})

	t.Run("should sample the exact level of a tile box a whole number of halvings wide", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 2, pyramidLevel(4*tileSize, 5))
	})

	t.Run("should not go past the coarsest level there is", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, 2, pyramidLevel(64*tileSize, 3))
	})
}
