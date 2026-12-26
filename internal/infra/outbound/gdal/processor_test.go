//go:build !windows

package gdal

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// fakeScript is a stand-in for the GDAL programs: a shell script that
// answers --version, records how it was called (program, arguments and the
// environment the adapter sets), writes its output file, and behaves as
// FAKE_GDAL_MODE says:
//
//	(unset)     writes the output file and succeeds
//	oldversion  reports GDAL 2.4.0 for --version
//	noversion   reports something that is not a GDAL version
//	fail        says "ERROR 4: file not found" and exits with 1
//	sleep       waits for 30 seconds
const fakeScript = `#!/bin/sh
program=$(basename "$0")
for a in "$@"; do
  if [ "$a" = "--version" ]; then
    case "$FAKE_GDAL_MODE" in
      oldversion) echo "GDAL 2.4.0, released 2018/12/14";;
      noversion) echo "something else entirely";;
      *) echo "GDAL 3.8.4, released 2024/02/08";;
    esac
    exit 0
  fi
done
if [ -n "$FAKE_GDAL_LOG" ]; then
  printf '%s' "$program" >> "$FAKE_GDAL_LOG"
  for a in "$@"; do printf ' %s' "$a" >> "$FAKE_GDAL_LOG"; done
  printf '\n' >> "$FAKE_GDAL_LOG"
  printf 'env GDAL_DISABLE_READDIR_ON_OPEN=%s CPL_VSIL_CURL_ALLOWED_EXTENSIONS=%s CPL_TMPDIR=%s GDAL_HTTP_TIMEOUT=%s GDAL_HTTP_MAX_RETRY=%s\n' \
    "$GDAL_DISABLE_READDIR_ON_OPEN" "$CPL_VSIL_CURL_ALLOWED_EXTENSIONS" "$CPL_TMPDIR" "$GDAL_HTTP_TIMEOUT" "$GDAL_HTTP_MAX_RETRY" >> "$FAKE_GDAL_LOG"
fi
if [ "$program" = "gdaldem" ]; then
  out="$3"
else
  for last; do :; done
  out="$last"
fi
case "$FAKE_GDAL_MODE" in
  fail)
    echo "ERROR 4: /vsicurl/https://example.test/TCI.tif: No such file or directory" >&2
    exit 1;;
  sleep)
    exec sleep 30;;
esac
printf 'fake-raster' > "$out"
printf 'sidecar' > "$out.aux.xml"
exit 0
`

// fakeGDAL writes the fake programs to a directory of the test and returns a
// Processor running them, plus where it records its calls.
func fakeGDAL(t *testing.T) (Processor, string) {
	t.Helper()

	dir := t.TempDir()
	processor := NewProcessor(filepath.Join(dir, "cache"))
	processor.warpBinary = filepath.Join(dir, "gdalwarp")
	processor.translateBinary = filepath.Join(dir, "gdal_translate")
	processor.demBinary = filepath.Join(dir, "gdaldem")
	for _, binary := range []string{processor.warpBinary, processor.translateBinary, processor.demBinary} {
		require.NoError(t, os.WriteFile(binary, []byte(fakeScript), 0o755))
	}

	log := filepath.Join(dir, "calls.txt")
	t.Setenv("FAKE_GDAL_LOG", log)
	t.Setenv("FAKE_GDAL_MODE", "")
	return processor, log
}

func mode(t *testing.T, mode string) {
	t.Helper()
	t.Setenv("FAKE_GDAL_MODE", mode)
}

// calls are the recorded calls of the fake programs, one list of fields per
// call, without the environment lines.
func calls(t *testing.T, log string) [][]string {
	t.Helper()

	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var recorded [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "env ") {
			continue
		}
		recorded = append(recorded, strings.Fields(line))
	}
	return recorded
}

// argument is the value following flag in a recorded call.
func argument(t *testing.T, call []string, flag string) string {
	t.Helper()
	for i := 0; i+1 < len(call); i++ {
		if call[i] == flag {
			return call[i+1]
		}
	}
	t.Fatalf("call %v has no %s", call, flag)
	return ""
}

// arguments are the values following flag in a recorded call.
func arguments(t *testing.T, call []string, flag string, count int) []string {
	t.Helper()
	for i := 0; i+count < len(call); i++ {
		if call[i] == flag {
			return call[i+1 : i+1+count]
		}
	}
	t.Fatalf("call %v has no %s with %d values", call, flag, count)
	return nil
}

// extentArgument is the -te of a recorded call, as numbers: west, south,
// east, north.
func extentArgument(t *testing.T, call []string) [4]float64 {
	t.Helper()
	var extent [4]float64
	for i, field := range arguments(t, call, "-te", 4) {
		value, err := strconv.ParseFloat(field, 64)
		require.NoError(t, err)
		extent[i] = value
	}
	return extent
}

func numberArgument(t *testing.T, call []string, flag string) float64 {
	t.Helper()
	value, err := strconv.ParseFloat(argument(t, call, flag), 64)
	require.NoError(t, err)
	return value
}

// testArea is a tenth of a degree around Itaquara, Bahia.
var testArea = domain.BoundingBox{
	MinLatitude: -13.5, MaxLatitude: -13.4,
	MinLongitude: -40.0, MaxLongitude: -39.9,
}

// mercatorOf recomputes the EPSG:3857 position the adapter is expected to
// ask GDAL for.
func mercatorOf(longitude, latitude float64) (float64, float64) {
	return 6378137.0 * longitude * math.Pi / 180,
		6378137.0 * math.Log(math.Tan(math.Pi/4+latitude*math.Pi/360))
}

func Test_Processor_Probe(t *testing.T) {
	t.Run("should report the GDAL version when the programs are there", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)

		// when
		info, err := processor.Probe(context.Background())

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.RasterToolInfo{Name: "GDAL", Version: "3.8.4"}, info)
	})

	t.Run("should refuse with an install hint when a program is missing", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		processor.demBinary = "gdaldem-that-does-not-exist"

		// when
		_, err := processor.Probe(context.Background())

		// then
		assert.ErrorIs(t, err, domain.ErrRasterToolUnavailable)
		assert.ErrorContains(t, err, `"gdaldem-that-does-not-exist" was not found on the PATH`)
		assert.ErrorContains(t, err, "brew install gdal")
		assert.ErrorContains(t, err, "apt install gdal-bin")
	})

	t.Run("should refuse a GDAL older than 3.0", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		mode(t, "oldversion")

		// when
		_, err := processor.Probe(context.Background())

		// then
		assert.ErrorIs(t, err, domain.ErrRasterToolUnavailable)
		assert.ErrorContains(t, err, "GDAL 2.4.0 is too old")
	})

	t.Run("should refuse a program that reports no GDAL version", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		mode(t, "noversion")

		// when
		_, err := processor.Probe(context.Background())

		// then
		assert.ErrorIs(t, err, domain.ErrRasterToolUnavailable)
		assert.ErrorContains(t, err, "did not report a GDAL version")
	})
}

func Test_Processor_WarpImagery(t *testing.T) {
	scene := domain.SatelliteScene{
		ID:       "S2A_24LUL_20261130_0_L2A",
		ImageURL: "https://example.test/TCI.tif",
	}

	t.Run("should warp the scenes onto the Web Mercator canvas and publish the PNG", func(t *testing.T) {
		// given
		processor, log := fakeGDAL(t)
		destination := filepath.Join(t.TempDir(), "canvas.png")
		require.NoError(t, os.WriteFile(destination, []byte("previous"), 0o644))
		second := domain.SatelliteScene{ID: "S2A_24LVL_20261130_1_L2A", ImageURL: "https://example.test/other.tif"}

		// when
		err := processor.WarpImagery(context.Background(), []domain.SatelliteScene{scene, second}, testArea, destination)

		// then
		require.NoError(t, err)
		content, err := os.ReadFile(destination)
		require.NoError(t, err)
		assert.Equal(t, "fake-raster", string(content), "the previous file was replaced whole")

		recorded := calls(t, log)
		require.Len(t, recorded, 1)
		call := recorded[0]
		assert.Equal(t, "gdalwarp", call[0])
		assert.Equal(t, "EPSG:3857", argument(t, call, "-t_srs"))
		assert.Equal(t, "bilinear", argument(t, call, "-r"))
		assert.Equal(t, "PNG", argument(t, call, "-of"))

		west, south := mercatorOf(testArea.MinLongitude, testArea.MinLatitude)
		east, north := mercatorOf(testArea.MaxLongitude, testArea.MaxLatitude)
		extent := arguments(t, call, "-te", 4)
		for i, expected := range []float64{west, south, east, north} {
			actual, err := strconv.ParseFloat(extent[i], 64)
			require.NoError(t, err)
			assert.InDelta(t, expected, actual, 0.001)
		}
		size := arguments(t, call, "-ts", 2)
		assert.Equal(t, strconv.Itoa(int(math.Round((east-west)/1.5))), size[0])
		assert.Equal(t, strconv.Itoa(int(math.Round((north-south)/1.5))), size[1])

		assert.Contains(t, call, "/vsicurl/https://example.test/TCI.tif")
		assert.Contains(t, call, "/vsicurl/https://example.test/other.tif")

		environment, err := os.ReadFile(log)
		require.NoError(t, err)
		assert.Contains(t, string(environment), "GDAL_DISABLE_READDIR_ON_OPEN=EMPTY_DIR")
		assert.Contains(t, string(environment), "CPL_VSIL_CURL_ALLOWED_EXTENSIONS=.tif")
		assert.Contains(t, string(environment), "CPL_TMPDIR="+processor.cacheDirectory)
		assert.Contains(t, string(environment), "GDAL_HTTP_TIMEOUT=60")

		leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(destination), "*"))
		require.NoError(t, err)
		assert.Equal(t, []string{destination}, leftovers, "no temporary or sidecar file is left behind")
	})

	t.Run("should wait longer for the slow INPE server when warping CBERS scenes", func(t *testing.T) {
		// given
		processor, log := fakeGDAL(t)
		destination := filepath.Join(t.TempDir(), "canvas.png")
		cbers := domain.SatelliteScene{
			ID: "CBERS4A_WPM_PCA_RGB321_20261108_197_130", Imagery: domain.ImageryCBERS,
			ImageURL: "https://example.test/cbers.tif",
		}

		// when
		err := processor.WarpImagery(context.Background(), []domain.SatelliteScene{cbers}, testArea, destination)

		// then
		require.NoError(t, err)
		environment, err := os.ReadFile(log)
		require.NoError(t, err)
		assert.Contains(t, string(environment), "GDAL_HTTP_TIMEOUT=300")
		assert.Contains(t, string(environment), "GDAL_HTTP_MAX_RETRY=5")
	})

	t.Run("should hand the scenes to gdalwarp cloudiest first, so the least cloudy paints on top", func(t *testing.T) {
		// given the scenes in preference order, least cloudy first
		processor, log := fakeGDAL(t)
		destination := filepath.Join(t.TempDir(), "canvas.png")
		clearer := domain.SatelliteScene{ID: "clearer", ImageURL: "https://example.test/clearer.tif", CloudCoverPercent: 2}
		cloudier := domain.SatelliteScene{ID: "cloudier", ImageURL: "https://example.test/cloudier.tif", CloudCoverPercent: 18}

		// when
		err := processor.WarpImagery(context.Background(), []domain.SatelliteScene{clearer, cloudier}, testArea, destination)

		// then gdalwarp paints its inputs in order, so the clearer scene
		// must be the last input to win where the two overlap
		require.NoError(t, err)
		call := calls(t, log)[0]
		assert.Equal(t, "/vsicurl/https://example.test/cloudier.tif", call[len(call)-3])
		assert.Equal(t, "/vsicurl/https://example.test/clearer.tif", call[len(call)-2])
	})

	t.Run("should cap the canvas side at 10000 pixels for a large area", func(t *testing.T) {
		// given
		processor, log := fakeGDAL(t)
		large := domain.BoundingBox{MinLatitude: -20, MaxLatitude: 0, MinLongitude: -50, MaxLongitude: -30}
		destination := filepath.Join(t.TempDir(), "canvas.png")

		// when
		err := processor.WarpImagery(context.Background(), []domain.SatelliteScene{scene}, large, destination)

		// then
		require.NoError(t, err)
		size := arguments(t, calls(t, log)[0], "-ts", 2)
		width, err := strconv.Atoi(size[0])
		require.NoError(t, err)
		height, err := strconv.Atoi(size[1])
		require.NoError(t, err)
		assert.LessOrEqual(t, width, 10000)
		assert.LessOrEqual(t, height, 10000)
		assert.Equal(t, 10000, max(width, height))
	})

	t.Run("should fail with what GDAL said and keep the previous file", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		mode(t, "fail")
		destination := filepath.Join(t.TempDir(), "canvas.png")
		require.NoError(t, os.WriteFile(destination, []byte("previous"), 0o644))

		// when
		err := processor.WarpImagery(context.Background(), []domain.SatelliteScene{scene}, testArea, destination)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildFailed)
		assert.ErrorContains(t, err, "gdalwarp exited with status 1")
		assert.ErrorContains(t, err, "ERROR 4:")
		content, readErr := os.ReadFile(destination)
		require.NoError(t, readErr)
		assert.Equal(t, "previous", string(content))
	})

	t.Run("should report the interruption when the context is cancelled", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		mode(t, "sleep")
		destination := filepath.Join(t.TempDir(), "canvas.png")
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		// when
		err := processor.WarpImagery(ctx, []domain.SatelliteScene{scene}, testArea, destination)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
		assert.NoFileExists(t, destination)
	})

	t.Run("should refuse to warp no scene", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)

		// when
		err := processor.WarpImagery(context.Background(), nil, testArea, filepath.Join(t.TempDir(), "canvas.png"))

		// then
		assert.ErrorIs(t, err, domain.ErrNoSceneFound)
	})
}

func Test_Processor_Hillshade(t *testing.T) {
	t.Run("should shade the elevation and warp the shading onto the canvas", func(t *testing.T) {
		// given
		processor, log := fakeGDAL(t)
		dir := t.TempDir()
		elevation := filepath.Join(dir, "elevation.tif")
		require.NoError(t, os.WriteFile(elevation, []byte("dem"), 0o644))
		destination := filepath.Join(dir, "hillshade.png")

		// when
		err := processor.Hillshade(context.Background(), elevation, testArea, destination)

		// then
		require.NoError(t, err)
		content, err := os.ReadFile(destination)
		require.NoError(t, err)
		assert.Equal(t, "fake-raster", string(content))

		recorded := calls(t, log)
		require.Len(t, recorded, 2)

		shade := recorded[0]
		assert.Equal(t, "gdaldem", shade[0])
		assert.Equal(t, "hillshade", shade[1])
		assert.Equal(t, elevation, shade[2])
		assert.Equal(t, "315", argument(t, shade, "-az"))
		assert.Equal(t, "45", argument(t, shade, "-alt"))
		assert.Contains(t, shade, "-compute_edges")
		expectedScale := domain.MetersPerDegree * math.Cos(-13.45*math.Pi/180)
		assert.InDelta(t, expectedScale, numberArgument(t, shade, "-s"), 1)

		warp := recorded[1]
		assert.Equal(t, "gdalwarp", warp[0])
		assert.Equal(t, "EPSG:3857", argument(t, warp, "-t_srs"))
		assert.Equal(t, "PNG", argument(t, warp, "-of"))
		assert.Equal(t, shade[3], warp[len(warp)-2], "the warp reads the file gdaldem shaded")

		leftovers, err := filepath.Glob(filepath.Join(dir, "*"))
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{elevation, destination}, leftovers,
			"the intermediate hillshade and its sidecar are removed")
	})

	t.Run("should fail with what gdaldem said", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		mode(t, "fail")
		destination := filepath.Join(t.TempDir(), "hillshade.png")

		// when
		err := processor.Hillshade(context.Background(), "elevation.tif", testArea, destination)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildFailed)
		assert.ErrorContains(t, err, "gdaldem exited with status 1")
		assert.NoFileExists(t, destination)
	})
}

func Test_Processor_CropElevation(t *testing.T) {
	// demBucket serves the existence of DEM tiles: the ones named in
	// present answer 200, every other 404, and every path asked is kept.
	demBucket := func(t *testing.T, present ...string) (*httptest.Server, *[]string) {
		t.Helper()
		var asked []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)
			for _, name := range present {
				if strings.Contains(r.URL.Path, name) {
					w.WriteHeader(http.StatusOK)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		t.Cleanup(server.Close)
		return server, &asked
	}

	t.Run("should crop the DEM tiles covering the area into a geographic GeoTIFF", func(t *testing.T) {
		// given an area spanning two one-degree tiles, of which the western
		// one is open ocean and does not exist in the bucket
		processor, log := fakeGDAL(t)
		bucket, asked := demBucket(t, "S14_00_W040_00")
		processor.demBase = bucket.URL
		area := domain.BoundingBox{MinLatitude: -13.53, MaxLatitude: -13.36, MinLongitude: -40.02, MaxLongitude: -39.85}
		destination := filepath.Join(t.TempDir(), "elevation.tif")

		// when
		err := processor.CropElevation(context.Background(), area, destination)

		// then
		require.NoError(t, err)
		assert.Len(t, *asked, 2, "both tiles were asked about")
		content, err := os.ReadFile(destination)
		require.NoError(t, err)
		assert.Equal(t, "fake-raster", string(content))

		recorded := calls(t, log)
		require.Len(t, recorded, 1)
		call := recorded[0]
		assert.Contains(t, call, "-nomd",
			"the PixelIsPoint metadata of the DEM must not be copied, or the registered extent sits half a pixel off")
		assert.Equal(t, "EPSG:4326", argument(t, call, "-t_srs"))
		extent := extentArgument(t, call)
		assert.Equal(t, -40.02, extent[0], "the western edge stays where the area has it")
		assert.Equal(t, -13.36, extent[3], "the northern edge stays where the area has it")
		assert.InDelta(t, -13.53, extent[1], elevationResolutionDegrees,
			"the southern edge is the area's, or one cell out at most")
		assert.InDelta(t, -39.85, extent[2], elevationResolutionDegrees,
			"the eastern edge is the area's, or one cell out at most")
		assert.Equal(t, "-9999", argument(t, call, "-dstnodata"))
		assert.Equal(t, "Float32", argument(t, call, "-ot"))
		assert.Equal(t, "GTiff", argument(t, call, "-of"))
		assert.Contains(t, call, "COMPRESS=DEFLATE")
		assert.Contains(t, call,
			"/vsicurl/"+bucket.URL+"/Copernicus_DSM_COG_10_S14_00_W040_00_DEM/Copernicus_DSM_COG_10_S14_00_W040_00_DEM.tif")
		for _, field := range call {
			assert.NotContains(t, field, "W041", "the missing ocean tile is left out")
		}
	})

	t.Run("should grow the extent to whole cells so the crop holds the whole area", func(t *testing.T) {
		// given the area a live build cropped 471 by 460 cells: 471.03 cells
		// wide and 460.07 high, which gdalwarp rounds down, leaving the crop
		// a fraction of a cell short of the eastern and southern edges
		processor, log := fakeGDAL(t)
		bucket, _ := demBucket(t, "S14_00_W040_00")
		processor.demBase = bucket.URL
		area := domain.BoundingBox{MinLatitude: -13.523899, MaxLatitude: -13.396101, MinLongitude: -39.995421, MaxLongitude: -39.864579}

		// when
		err := processor.CropElevation(context.Background(), area, filepath.Join(t.TempDir(), "elevation.tif"))

		// then the extent is a whole number of cells, 472 by 461, and holds
		// the area on every side
		require.NoError(t, err)
		recorded := calls(t, log)
		require.Len(t, recorded, 1)
		extent := extentArgument(t, recorded[0])
		west, south, east, north := extent[0], extent[1], extent[2], extent[3]
		assert.Equal(t, area.MinLongitude, west)
		assert.Equal(t, area.MaxLatitude, north)
		assert.GreaterOrEqual(t, east, area.MaxLongitude)
		assert.LessOrEqual(t, south, area.MinLatitude)
		assert.InDelta(t, 472, (east-west)/elevationResolutionDegrees, 1e-6)
		assert.InDelta(t, 461, (north-south)/elevationResolutionDegrees, 1e-6)
	})

	t.Run("should grow the extent to whole cells in the northern and eastern hemispheres too", func(t *testing.T) {
		// given the live build's area mirrored across the equator and the
		// prime meridian
		processor, log := fakeGDAL(t)
		bucket, _ := demBucket(t, "N13_00_E039_00")
		processor.demBase = bucket.URL
		area := domain.BoundingBox{MinLatitude: 13.396101, MaxLatitude: 13.523899, MinLongitude: 39.864579, MaxLongitude: 39.995421}

		// when
		err := processor.CropElevation(context.Background(), area, filepath.Join(t.TempDir(), "elevation.tif"))

		// then
		require.NoError(t, err)
		recorded := calls(t, log)
		require.Len(t, recorded, 1)
		extent := extentArgument(t, recorded[0])
		west, south, east, north := extent[0], extent[1], extent[2], extent[3]
		assert.Equal(t, area.MinLongitude, west)
		assert.Equal(t, area.MaxLatitude, north)
		assert.GreaterOrEqual(t, east, area.MaxLongitude)
		assert.LessOrEqual(t, south, area.MinLatitude)
		assert.InDelta(t, 472, (east-west)/elevationResolutionDegrees, 1e-6)
		assert.InDelta(t, 461, (north-south)/elevationResolutionDegrees, 1e-6)
	})

	t.Run("should name the tiles of the northern and eastern hemispheres", func(t *testing.T) {
		// given
		processor, _ := fakeGDAL(t)
		bucket, asked := demBucket(t, "N05_00_E010_00")
		processor.demBase = bucket.URL
		area := domain.BoundingBox{MinLatitude: 5.1, MaxLatitude: 5.2, MinLongitude: 10.1, MaxLongitude: 10.2}

		// when
		err := processor.CropElevation(context.Background(), area, filepath.Join(t.TempDir(), "elevation.tif"))

		// then
		require.NoError(t, err)
		require.Len(t, *asked, 1)
		assert.Contains(t, (*asked)[0], "Copernicus_DSM_COG_10_N05_00_E010_00_DEM")
	})

	t.Run("should fail as a download that found nothing when no tile exists", func(t *testing.T) {
		// given
		processor, log := fakeGDAL(t)
		bucket, _ := demBucket(t)
		processor.demBase = bucket.URL
		destination := filepath.Join(t.TempDir(), "elevation.tif")

		// when
		err := processor.CropElevation(context.Background(), testArea, destination)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.Empty(t, calls(t, log), "GDAL is not run")
		assert.NoFileExists(t, destination)
	})
}
