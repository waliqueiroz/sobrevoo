// Package gdal implements domain.RasterProcessor with the GDAL programs the
// user installs (gdalwarp, gdal_translate and gdaldem), the same way the
// videoencoder adapter runs the user's ffmpeg: the tool is found on the PATH
// at run time, and whoever never runs "geodata build" never needs it. The
// remote imagery and elevation files are read by GDAL itself through
// /vsicurl/, which fetches only the byte ranges the output needs.
package gdal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/atomicfile"
)

const (
	// canvasResolutionMeters is the ground resolution of the Web Mercator
	// canvas the imagery and the hillshade are warped onto, and
	// canvasMaxSidePixels caps each side of it: a larger area is warped at a
	// coarser resolution instead of growing without bound. The
	// basemapcomposer adapter projects the map features onto the same
	// canvas, reading its size from the warped image itself.
	canvasResolutionMeters = 1.5
	canvasMaxSidePixels    = 10000

	// earthRadiusMeters is the radius of the sphere Web Mercator projects
	// onto (EPSG:3857).
	earthRadiusMeters = 6378137.0

	// elevationResolutionDegrees is the cell size of the cropped elevation:
	// one arc-second, the native resolution of the Copernicus DEM GLO-30.
	elevationResolutionDegrees = 1.0 / 3600

	// elevationNoData is the value the cropped elevation carries where the
	// DEM has no data, the value the elevation reader expects.
	elevationNoData = -9999

	// demBaseURL is where the Copernicus DEM GLO-30 tiles live, one
	// one-degree tile per directory, named after its south-west corner.
	demBaseURL = "https://copernicus-dem-30m.s3.eu-central-1.amazonaws.com"

	// maxDEMTiles bounds how many one-degree DEM tiles one crop may span,
	// so a mistaken area fails instead of asking GDAL for half the planet.
	maxDEMTiles = 400

	// errorTailBytes is how much of what a GDAL program says on its standard
	// error goes into the error of a run that failed: the end, where the
	// reason is.
	errorTailBytes = 2048
)

// How to get GDAL, as the messages of a program that is missing say it.
const installHint = "macOS: brew install gdal; Debian/Ubuntu: sudo apt install gdal-bin; Windows: winget install OSGeo.GDAL"

// Processor implements domain.RasterProcessor with the GDAL programs. The
// zero value is not usable; build one with NewProcessor.
type Processor struct {
	// cacheDirectory is where GDAL may keep its temporary files (the
	// vsicurl range cache itself lives in the process memory, sized by the
	// environment run sets). It is created when missing, and may be empty.
	cacheDirectory string

	// The programs, looked for on the PATH unless they are paths. Fields,
	// not constants, so tests can point them at fake programs.
	warpBinary      string
	translateBinary string
	demBinary       string

	// demBase is demBaseURL, a field so tests can serve the DEM tiles
	// themselves; client is what asks whether a DEM tile exists.
	demBase string
	client  *http.Client

	// httpTimeoutSeconds, httpMaxRetry and httpRetryDelaySeconds are how
	// patiently GDAL reads remote files; zero means the defaults run
	// applies. WarpImagery raises them on its copy when the scenes are
	// CBERS-4A: the INPE server is slow on range requests, and a window of
	// one scene took minutes in the test that motivated stage 21.
	httpTimeoutSeconds    int
	httpMaxRetry          int
	httpRetryDelaySeconds int
}

// NewProcessor creates a Processor that runs the GDAL programs found on the
// PATH and keeps GDAL's temporary files in cacheDirectory.
func NewProcessor(cacheDirectory string) Processor {
	return Processor{
		cacheDirectory:  cacheDirectory,
		warpBinary:      "gdalwarp",
		translateBinary: "gdal_translate",
		demBinary:       "gdaldem",
		demBase:         demBaseURL,
		client:          &http.Client{Timeout: 30 * time.Second},
	}
}

// Probe finds the three GDAL programs and checks the version gdalwarp
// reports: 3.0 or newer, the first series whose /vsicurl/ reading of cloud
// optimized GeoTIFFs this adapter relies on.
func (p Processor) Probe(ctx context.Context) (domain.RasterToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return domain.RasterToolInfo{}, interrupted(err)
	}
	for _, binary := range []string{p.warpBinary, p.translateBinary, p.demBinary} {
		if _, err := exec.LookPath(binary); err != nil {
			return domain.RasterToolInfo{}, unavailable(binary, err)
		}
	}

	output, err := exec.CommandContext(ctx, p.warpBinary, "--version").Output()
	if err != nil {
		if ctx.Err() != nil {
			return domain.RasterToolInfo{}, interrupted(ctx.Err())
		}
		return domain.RasterToolInfo{}, unavailable(p.warpBinary, err)
	}
	version, major, ok := parseVersion(output)
	if !ok {
		return domain.RasterToolInfo{}, fmt.Errorf("%w: %q did not report a GDAL version; install GDAL 3.0 or newer (%s), then check it with: %s --version",
			domain.ErrRasterToolUnavailable, p.warpBinary, installHint, p.warpBinary)
	}
	if major < 3 {
		return domain.RasterToolInfo{}, fmt.Errorf("%w: GDAL %s is too old, geodata build needs GDAL 3.0 or newer; install a newer GDAL (%s), then check it with: %s --version",
			domain.ErrRasterToolUnavailable, version, installHint, p.warpBinary)
	}
	return domain.RasterToolInfo{Name: "GDAL", Version: version}, nil
}

// versionPattern reads the version off what gdalwarp prints for --version:
// "GDAL 3.8.4, released 2024/02/08".
var versionPattern = regexp.MustCompile(`^GDAL (\d+)\.(\d+)\.(\d+)`)

// parseVersion is the version in output and its major number.
func parseVersion(output []byte) (version string, major int, ok bool) {
	match := versionPattern.FindSubmatch(bytes.TrimSpace(output))
	if match == nil {
		return "", 0, false
	}
	major, err := strconv.Atoi(string(match[1]))
	if err != nil {
		return "", 0, false
	}
	return string(match[1]) + "." + string(match[2]) + "." + string(match[3]), major, true
}

// WarpImagery warps the imagery of scenes onto the Web Mercator canvas of
// area as one PNG. With two scenes gdalwarp mosaics them; a scene's black
// border outside its footprint is declared no-data, so it never paints over
// what the other scene covers (a truly black pixel of imagery is painted
// black again by the empty canvas, so nothing is lost). gdalwarp paints
// its inputs in order, each over the previous, so the scenes — which come
// least cloudy first — are handed over in reverse: the least cloudy one
// paints last and wins where the two overlap.
func (p Processor) WarpImagery(ctx context.Context, scenes []domain.SatelliteScene, area domain.BoundingBox, destination string) error {
	if len(scenes) == 0 {
		return fmt.Errorf("%w: no scene was given to warp", domain.ErrNoSceneFound)
	}
	canvas, err := canvasOf(area)
	if err != nil {
		return err
	}

	arguments := []string{
		"-overwrite",
		"-t_srs", "EPSG:3857",
		"-te", number(canvas.west), number(canvas.south), number(canvas.east), number(canvas.north),
		"-ts", strconv.Itoa(canvas.width), strconv.Itoa(canvas.height),
		"-r", "bilinear",
		"-srcnodata", "0",
		"-of", "PNG",
	}
	for _, scene := range scenes {
		if scene.Imagery == domain.ImageryCBERS {
			p.httpTimeoutSeconds = 300
			p.httpMaxRetry = 5
			p.httpRetryDelaySeconds = 5
		}
	}
	for i := len(scenes) - 1; i >= 0; i-- {
		if scenes[i].ImageURL == "" {
			return fmt.Errorf("%w: scene %q has no imagery address", domain.ErrGeoDataBuildFailed, scenes[i].ID)
		}
		arguments = append(arguments, "/vsicurl/"+scenes[i].ImageURL)
	}

	return p.publish(ctx, destination, func(temporary string) error {
		return p.run(ctx, p.warpBinary, append(arguments, temporary)...)
	})
}

// Hillshade shades the elevation at elevationPath (azimuth 315°, altitude
// 45°, the usual cartographic light from the north-west) and warps the
// shading onto the Web Mercator canvas of area as one grayscale PNG.
func (p Processor) Hillshade(ctx context.Context, elevationPath string, area domain.BoundingBox, destination string) error {
	canvas, err := canvasOf(area)
	if err != nil {
		return err
	}

	shaded, err := os.CreateTemp(filepath.Dir(destination), ".sobrevoo-hillshade-*.tif")
	if err != nil {
		return failed("creating the hillshade file", err)
	}
	shadedPath := shaded.Name()
	shaded.Close()
	// gdaldem has no overwrite flag and may refuse a file that already
	// exists, so only the unique name is kept, not the empty file.
	os.Remove(shadedPath)
	defer os.Remove(shadedPath)
	defer os.Remove(shadedPath + ".aux.xml")

	// The elevation grid is in degrees and its values in meters, so gdaldem
	// needs the ratio between them at the middle latitude of the area, or
	// the shading would come out flat.
	scale := domain.MetersPerDegree * math.Cos((area.MinLatitude+area.MaxLatitude)/2*math.Pi/180)
	if err := p.run(ctx, p.demBinary, "hillshade", elevationPath, shadedPath,
		"-az", "315", "-alt", "45", "-s", number(scale), "-compute_edges", "-of", "GTiff"); err != nil {
		return err
	}

	return p.publish(ctx, destination, func(temporary string) error {
		return p.run(ctx, p.warpBinary,
			"-overwrite",
			"-t_srs", "EPSG:3857",
			"-te", number(canvas.west), number(canvas.south), number(canvas.east), number(canvas.north),
			"-ts", strconv.Itoa(canvas.width), strconv.Itoa(canvas.height),
			"-r", "bilinear",
			"-of", "PNG",
			shadedPath, temporary)
	})
}

// CropElevation downloads the Copernicus DEM GLO-30 tiles covering area
// through /vsicurl/ and writes the crop as a geographic (EPSG:4326) float32
// GeoTIFF, DEFLATE-compressed, with elevationNoData where the DEM has no
// data. A one-degree tile the bucket does not have — open ocean — is left
// out instead of failing the crop; only when no tile exists at all does the
// crop fail, as a download that found nothing.
//
// The DEM tiles are PixelIsPoint, and gdalwarp copies that AREA_OR_POINT=
// Point metadata over by default: the tiepoint then names the center of the
// corner pixel instead of its corner, so the extent the registry reads back
// sits half a pixel off the area that was asked for, and a second build of
// the same area is not refused as already covered. -nomd drops the copied
// metadata, the crop comes out AREA_OR_POINT=Area, and its registered
// extent is the extent the file really has.
//
// The extent handed to gdalwarp is the area grown to whole cells:
// gdalwarp rounds the cell count of -te/-tr to the nearest whole number, so
// an area 471.03 cells wide would come out 471 cells wide and stop short of
// its eastern edge, and the registry would then not see the area as covered.
// The western and northern edges stay where they are; the eastern and
// southern ones move out to the next whole cell (elevationExtent).
func (p Processor) CropElevation(ctx context.Context, area domain.BoundingBox, destination string) error {
	if err := checkArea(area); err != nil {
		return err
	}
	// The DEM tiles are looked up for the grown extent, so a crop whose
	// last cell reaches across a whole degree still reads the tile there.
	west, south, east, north := elevationExtent(area)
	grown := domain.BoundingBox{MinLatitude: south, MaxLatitude: north, MinLongitude: west, MaxLongitude: east}
	urls, err := p.demTileURLs(ctx, grown)
	if err != nil {
		return err
	}
	if len(urls) == 0 {
		return fmt.Errorf("%w: no Copernicus DEM GLO-30 tile covers this area", domain.ErrGeoDataDownloadFailed)
	}

	arguments := []string{
		"-overwrite",
		"-nomd",
		"-t_srs", "EPSG:4326",
		"-te", number(west), number(south), number(east), number(north),
		"-tr", number(elevationResolutionDegrees), number(elevationResolutionDegrees),
		"-r", "bilinear",
		"-dstnodata", strconv.Itoa(elevationNoData),
		"-ot", "Float32",
		"-of", "GTiff",
		"-co", "COMPRESS=DEFLATE",
		"-co", "PREDICTOR=3",
		"-co", "TILED=YES",
	}
	for _, url := range urls {
		arguments = append(arguments, "/vsicurl/"+url)
	}

	return p.publish(ctx, destination, func(temporary string) error {
		return p.run(ctx, p.warpBinary, append(arguments, temporary)...)
	})
}

// elevationExtent is the extent the elevation of area is cropped to: area
// with its eastern and southern edges moved out to the next whole cell of
// elevationResolutionDegrees, so the crop is a whole number of cells that
// holds all of area, less than one cell more on each of those two sides
// (a whole cell more only where floating point puts an exact fit a hair
// over: one extra cell is harmless, a crop a hair short is not).
func elevationExtent(area domain.BoundingBox) (west, south, east, north float64) {
	columns := math.Ceil((area.MaxLongitude - area.MinLongitude) / elevationResolutionDegrees)
	rows := math.Ceil((area.MaxLatitude - area.MinLatitude) / elevationResolutionDegrees)
	return area.MinLongitude,
		area.MaxLatitude - rows*elevationResolutionDegrees,
		area.MinLongitude + columns*elevationResolutionDegrees,
		area.MaxLatitude
}

// demTileURLs are the addresses of the one-degree DEM tiles intersecting
// area that the bucket actually has. Existence is asked with a HEAD request
// per tile; any answer other than a plain 404 keeps the tile, so a network
// problem is reported by GDAL's own download, with its message, instead of
// silently cropping a smaller area.
func (p Processor) demTileURLs(ctx context.Context, area domain.BoundingBox) ([]string, error) {
	var urls []string
	for latitude := math.Floor(area.MinLatitude); latitude < area.MaxLatitude; latitude++ {
		for longitude := math.Floor(area.MinLongitude); longitude < area.MaxLongitude; longitude++ {
			urls = append(urls, p.demTileURL(int(latitude), int(longitude)))
			if len(urls) > maxDEMTiles {
				return nil, fmt.Errorf("%w: the area spans more than %d one-degree elevation tiles", domain.ErrInvalidBuildRequest, maxDEMTiles)
			}
		}
	}

	existing := urls[:0]
	for _, url := range urls {
		exists, err := p.demTileExists(ctx, url)
		if err != nil {
			return nil, err
		}
		if exists {
			existing = append(existing, url)
		}
	}
	return existing, nil
}

// demTileURL is the address of the DEM tile whose south-west corner is the
// given whole degrees: Copernicus_DSM_COG_10_S14_00_W040_00_DEM for the tile
// from -14° to -13° of latitude and -40° to -39° of longitude.
func (p Processor) demTileURL(latitude, longitude int) string {
	name := fmt.Sprintf("Copernicus_DSM_COG_10_%s%02d_00_%s%03d_00_DEM",
		hemisphere(latitude, "S", "N"), abs(latitude),
		hemisphere(longitude, "W", "E"), abs(longitude))
	return p.demBase + "/" + name + "/" + name + ".tif"
}

func hemisphere(degrees int, negative, positive string) string {
	if degrees < 0 {
		return negative
	}
	return positive
}

func abs(degrees int) int {
	if degrees < 0 {
		return -degrees
	}
	return degrees
}

// demTileExists asks the bucket whether the tile is there. Only a 404 says
// it is not; a request that cannot be made at all keeps the tile (see
// demTileURLs), except when the context is what stopped it.
func (p Processor) demTileExists(ctx context.Context, url string) (bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return true, nil
	}
	request.Header.Set("User-Agent", "sobrevoo/geodata-build")
	response, err := p.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return false, interrupted(ctx.Err())
		}
		return true, nil
	}
	defer response.Body.Close()
	return response.StatusCode != http.StatusNotFound, nil
}

// canvas is the Web Mercator extent of an area and the pixel size it is
// warped to.
type canvas struct {
	west, south, east, north float64 // EPSG:3857 meters
	width, height            int     // pixels
}

// canvasOf is the canvas of area: its Web Mercator extent at
// canvasResolutionMeters, coarsened only as much as the side cap asks.
func canvasOf(area domain.BoundingBox) (canvas, error) {
	if err := checkArea(area); err != nil {
		return canvas{}, err
	}
	west, south := mercator(area.MinLongitude, area.MinLatitude)
	east, north := mercator(area.MaxLongitude, area.MaxLatitude)

	resolution := math.Max(canvasResolutionMeters,
		math.Max((east-west)/canvasMaxSidePixels, (north-south)/canvasMaxSidePixels))
	return canvas{
		west: west, south: south, east: east, north: north,
		width:  max(1, int(math.Round((east-west)/resolution))),
		height: max(1, int(math.Round((north-south)/resolution))),
	}, nil
}

// mercator projects a longitude and latitude to EPSG:3857 meters, with the
// latitude held to the edge of what Web Mercator covers.
func mercator(longitude, latitude float64) (x, y float64) {
	latitude = math.Min(math.Max(latitude, -domain.MaxMercatorLatitude), domain.MaxMercatorLatitude)
	return earthRadiusMeters * longitude * math.Pi / 180,
		earthRadiusMeters * math.Log(math.Tan(math.Pi/4+latitude*math.Pi/360))
}

// checkArea refuses an area no build can work on: one crossing the
// antimeridian, or with no extent. The domain refuses these before any
// adapter is called; this keeps a wrong call from becoming a wrong file.
func checkArea(area domain.BoundingBox) error {
	if area.CrossesAntimeridian {
		return fmt.Errorf("%w: the area crosses the antimeridian, which geodata build does not support", domain.ErrInvalidBuildRequest)
	}
	if !(area.MinLatitude < area.MaxLatitude) || !(area.MinLongitude < area.MaxLongitude) {
		return fmt.Errorf("%w: the area has no extent", domain.ErrInvalidBuildRequest)
	}
	return nil
}

// publish runs produce on a temporary file next to destination and renames
// it over destination only when produce succeeds, so a failed or interrupted
// build never leaves a partial file where a registered source points.
func (p Processor) publish(ctx context.Context, destination string, produce func(temporary string) error) error {
	if err := ctx.Err(); err != nil {
		return interrupted(err)
	}
	err := atomicfile.PublishPath(destination, true, func(temporary string) error {
		defer os.Remove(temporary + ".aux.xml")
		return produce(temporary)
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, domain.ErrGeoDataBuildInterrupted) ||
		errors.Is(err, domain.ErrRasterToolUnavailable) ||
		errors.Is(err, domain.ErrGeoDataBuildFailed) {
		return err
	}
	return failed("writing "+destination, err)
}

// run runs one GDAL program to the end, with the environment that makes its
// /vsicurl/ reading of the remote files behave: only .tif addresses are
// followed, no directory listing is attempted next to them, and the range
// cache is big enough for a scene. A program that is not there is
// ErrRasterToolUnavailable, one that fails is ErrGeoDataBuildFailed with
// the end of what it said, and a stopped context is
// ErrGeoDataBuildInterrupted.
func (p Processor) run(ctx context.Context, binary string, arguments ...string) error {
	if err := ctx.Err(); err != nil {
		return interrupted(err)
	}
	if p.cacheDirectory != "" {
		if err := os.MkdirAll(p.cacheDirectory, 0o755); err != nil {
			return failed("creating the cache directory "+p.cacheDirectory, err)
		}
	}

	timeout, maxRetry, retryDelay := p.httpTimeoutSeconds, p.httpMaxRetry, p.httpRetryDelaySeconds
	if timeout == 0 {
		timeout = 60
	}
	if maxRetry == 0 {
		maxRetry = 3
	}
	if retryDelay == 0 {
		retryDelay = 2
	}

	command := exec.CommandContext(ctx, binary, arguments...)
	command.Env = append(os.Environ(),
		"GDAL_DISABLE_READDIR_ON_OPEN=EMPTY_DIR",
		"CPL_VSIL_CURL_ALLOWED_EXTENSIONS=.tif",
		"CPL_VSIL_CURL_CACHE_SIZE=268435456",
		"VSI_CACHE=TRUE",
		"VSI_CACHE_SIZE=268435456",
		"GDAL_CACHEMAX=512",
		"GDAL_HTTP_MAX_RETRY="+strconv.Itoa(maxRetry),
		"GDAL_HTTP_RETRY_DELAY="+strconv.Itoa(retryDelay),
		"GDAL_HTTP_TIMEOUT="+strconv.Itoa(timeout),
	)
	if p.cacheDirectory != "" {
		command.Env = append(command.Env, "CPL_TMPDIR="+p.cacheDirectory)
	}

	stderr := &tailBuffer{limit: errorTailBytes}
	command.Stderr = stderr

	err := command.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return interrupted(ctx.Err())
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return unavailable(binary, err)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		name := filepath.Base(binary)
		if said := stderr.String(); said != "" {
			return fmt.Errorf("%w: %s exited with status %d: %s", domain.ErrGeoDataBuildFailed, name, exit.ExitCode(), said)
		}
		return fmt.Errorf("%w: %s exited with status %d", domain.ErrGeoDataBuildFailed, name, exit.ExitCode())
	}
	return failed("running "+filepath.Base(binary), err)
}

// unavailable is the error for a GDAL program that cannot be run: one that
// is not there says what to install and how to check it; any other says why
// it could not be run.
func unavailable(binary string, cause error) error {
	if errors.Is(cause, exec.ErrNotFound) || errors.Is(cause, fs.ErrNotExist) {
		where := ""
		if !strings.ContainsRune(binary, filepath.Separator) && !strings.ContainsRune(binary, '/') {
			where = " on the PATH"
		}
		return fmt.Errorf("%w: %q was not found%s; install GDAL (%s), then check it with: %s --version",
			domain.ErrRasterToolUnavailable, binary, where, installHint, binary)
	}
	return fmt.Errorf("%w: %q could not be run: %w", domain.ErrRasterToolUnavailable, binary, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}

// failed wraps a step of the build that could not be done.
func failed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataBuildFailed, step, cause)
}

// number writes a float the way a GDAL argument takes it, without an
// exponent for the magnitudes used here.
func number(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// tailBuffer keeps the last limit bytes written to it: what a program said
// last is what says why it stopped.
type tailBuffer struct {
	limit int
	data  []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if len(b.data) > b.limit {
		b.data = append([]byte(nil), b.data[len(b.data)-b.limit:]...)
	}
	return len(p), nil
}

// String is what was kept, with the blank space at both ends taken off.
func (b *tailBuffer) String() string {
	return string(bytes.TrimSpace(b.data))
}
