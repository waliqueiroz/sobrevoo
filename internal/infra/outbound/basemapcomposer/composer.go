// Package basemapcomposer implements domain.BaseMapComposer: it draws the
// map features of a build — roads, water and place names, rendered by this
// tool itself from OpenStreetMap data — over the base image the raster
// processor warped (satellite imagery, or a hillshade for the map style),
// cuts the result into Web Mercator tiles and writes them as an MBTiles
// base map the registry and the slice reader already understand.
package basemapcomposer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/atomicfile"
)

const (
	// minZoom and maxZoom bound the tile levels a built base map carries.
	// Level 17 is about 1.2 m/px at the equator, just past the 1.5 m/px
	// canvas, so the closest camera never asks for detail that is not
	// there; level 11 still shows the whole area of a long track. The most
	// detailed level actually written follows the resolution of the canvas
	// (topZoom): a large area is warped onto a coarser canvas, and writing
	// level-17 tiles of it would only upscale the same pixels into far
	// more tiles.
	minZoom = 11
	maxZoom = 17

	// tileSize is the side of one tile, in pixels.
	tileSize = 256

	// earthRadiusMeters is the radius of the sphere Web Mercator projects
	// onto (EPSG:3857), the same the gdal adapter warps the canvas with.
	earthRadiusMeters = 6378137.0
)

// landColor is the ground the map style tints its hillshade with, and
// landShadeMin/landShadeSpan how much the shading darkens or lightens it:
// a flat area (shade one half) keeps almost exactly the land color.
var landColor = color.NRGBA{R: 205, G: 222, B: 188, A: 255}

const (
	landShadeMin  = 0.72
	landShadeSpan = 0.38
)

// Composer draws base maps. The zero value is ready to use; New exists so
// the composition root reads like the other adapters.
type Composer struct{}

// New creates a Composer.
func New() Composer {
	return Composer{}
}

// Compose draws request.Features over the base image of request — nothing
// for the satellite style, which is imagery alone — and writes the tiles
// to request.Destination, published whole or not at all. The base image is
// the Web Mercator canvas of request.Area the raster processor warped, so
// its size and the area together say where every feature falls. A base
// image that cannot be read or a destination that cannot be written is
// ErrGeoDataBuildFailed; a stopped context is ErrGeoDataBuildInterrupted.
func (c Composer) Compose(ctx context.Context, request domain.ComposeRequest) error {
	if err := ctx.Err(); err != nil {
		return interrupted(err)
	}
	if request.Destination == "" || request.Name == "" {
		return fmt.Errorf("%w: the base map needs a name and a destination", domain.ErrGeoDataBuildFailed)
	}
	if request.Area.CrossesAntimeridian ||
		!(request.Area.MinLatitude < request.Area.MaxLatitude) ||
		!(request.Area.MinLongitude < request.Area.MaxLongitude) {
		return fmt.Errorf("%w: the area has no extent, or crosses the antimeridian, which geodata build does not support", domain.ErrInvalidBuildRequest)
	}

	canvas, err := readBaseImage(request.BaseImagePath)
	if err != nil {
		return err
	}
	projection := projectionOf(request.Area, canvas.Bounds())

	if request.Style == domain.BuildStyleMap {
		tintHillshade(canvas)
	}
	if request.Imagery == domain.ImageryCBERS {
		correctCBERSColor(canvas)
	}
	if request.Style != domain.BuildStyleSatellite {
		drawFeatures(canvas, projection, request)
	}
	if err := ctx.Err(); err != nil {
		return interrupted(err)
	}

	err = atomicfile.PublishPath(request.Destination, true, func(temporary string) error {
		return writeMBTiles(ctx, temporary, canvas, projection, request)
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, domain.ErrGeoDataBuildInterrupted) ||
		errors.Is(err, domain.ErrGeoDataBuildFailed) {
		return err
	}
	return failed("writing "+request.Destination, err)
}

// readBaseImage decodes the warped PNG into the RGBA canvas features are
// drawn on.
func readBaseImage(path string) (*image.RGBA, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, failed("reading the base image "+path, err)
	}
	defer file.Close()

	decoded, err := png.Decode(file)
	if err != nil {
		return nil, failed("reading the base image "+path, err)
	}
	return canvasOf(decoded), nil
}

// canvasOf is the decoded base image as the RGBA canvas features are drawn
// on. An opaque PNG — what the raster processor writes — already decodes
// to an *image.RGBA anchored at the origin, and it is used as it stands:
// the canvas can be 10000 by 10000, and copying it would double the memory
// of the largest step of the build for nothing. Anything else is copied
// into a fresh canvas at the origin.
func canvasOf(decoded image.Image) *image.RGBA {
	if canvas, ok := decoded.(*image.RGBA); ok && canvas.Bounds().Min == (image.Point{}) {
		return canvas
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), decoded, bounds.Min, draw.Src)
	return canvas
}

// tintHillshade turns the grayscale shading of the map style into tinted
// relief: the land color, darkened on slopes facing away from the light
// and lightened on slopes facing it.
func tintHillshade(canvas *image.RGBA) {
	for i := 0; i+3 < len(canvas.Pix); i += 4 {
		shade := float64(int(canvas.Pix[i])+int(canvas.Pix[i+1])+int(canvas.Pix[i+2])) / (3 * 255)
		factor := landShadeMin + landShadeSpan*shade
		canvas.Pix[i] = clampByte(float64(landColor.R) * factor)
		canvas.Pix[i+1] = clampByte(float64(landColor.G) * factor)
		canvas.Pix[i+2] = clampByte(float64(landColor.B) * factor)
		canvas.Pix[i+3] = 255
	}
}

// The color correction of CBERS-4A imagery, calibrated on the real scene
// that motivated stage 21 (Itaquara, 2026-11-08) and judged there by the
// user: the raw fused product is washed out and pink-lavender shifted, so
// each channel is stretched between its 2nd and 98th percentile over the
// canvas — which also absorbs the much darker radiometry of the older
// scenes — and the saturation is then raised around the luminance. The
// correction changes color only, never resolution: every pixel of the
// canvas keeps its place, and black nodata stays black. The iridescent
// blue and magenta fringes the fusion leaves on dark vegetation stay too;
// they are in the source, and the README declares them.
const (
	cbersStretchLowPercentile  = 2.0
	cbersStretchHighPercentile = 98.0
	cbersSaturation            = 1.6
)

// correctCBERSColor applies the CBERS-4A color correction to the warped
// canvas, before any feature is drawn over it, so roads, water and labels
// keep the colors every other base map has.
func correctCBERSColor(canvas *image.RGBA) {
	// The exact histogram of each channel, black nodata left out: nodata
	// is the absence of imagery, and counting it would pull the stretch
	// toward black wherever a scene edge crosses the canvas.
	var histograms [3][256]int
	counted := 0
	for i := 0; i+3 < len(canvas.Pix); i += 4 {
		if canvas.Pix[i] == 0 && canvas.Pix[i+1] == 0 && canvas.Pix[i+2] == 0 {
			continue
		}
		histograms[0][canvas.Pix[i]]++
		histograms[1][canvas.Pix[i+1]]++
		histograms[2][canvas.Pix[i+2]]++
		counted++
	}
	if counted == 0 {
		return
	}

	var low, high [3]float64
	for channel := range histograms {
		low[channel] = percentileOf(histograms[channel], counted, cbersStretchLowPercentile)
		high[channel] = percentileOf(histograms[channel], counted, cbersStretchHighPercentile)
		if high[channel]-low[channel] < 1 {
			// A flat channel has nothing to stretch, and stretching the
			// fraction of a step between its percentiles would only
			// amplify noise; leave it as it is.
			low[channel], high[channel] = 0, 255
		}
	}

	for i := 0; i+3 < len(canvas.Pix); i += 4 {
		if canvas.Pix[i] == 0 && canvas.Pix[i+1] == 0 && canvas.Pix[i+2] == 0 {
			continue
		}
		var stretched [3]float64
		for channel := range stretched {
			stretched[channel] = (float64(canvas.Pix[i+channel]) - low[channel]) * 255 / (high[channel] - low[channel])
		}
		luminance := 0.299*stretched[0] + 0.587*stretched[1] + 0.114*stretched[2]
		for channel := range stretched {
			canvas.Pix[i+channel] = clampByte(luminance + cbersSaturation*(stretched[channel]-luminance))
		}
		canvas.Pix[i+3] = 255
	}
}

// percentileOf is the value of a channel histogram at a percentile of the
// counted pixels, interpolated inside the bin it falls in, the way the
// calibrated preview measured it.
func percentileOf(histogram [256]int, counted int, percentile float64) float64 {
	target := percentile / 100 * float64(counted-1)
	seen := 0
	for value, bin := range histogram {
		if bin == 0 {
			continue
		}
		if float64(seen+bin) > target {
			return float64(value) + (target-float64(seen))/float64(bin)
		}
		seen += bin
	}
	return 255
}

func clampByte(value float64) uint8 {
	return uint8(math.Min(255, math.Max(0, math.Round(value))))
}

// projection maps geographic coordinates onto canvas pixels: the canvas is
// the Web Mercator extent of the area, so a point falls where its projected
// position sits between the extent's edges. resolution is the ground size
// of one canvas pixel, in meters, which turns feature widths and label
// sizes from meters into pixels.
type projection struct {
	west, south, east, north float64 // EPSG:3857 meters
	width, height            int     // canvas pixels
	resolution               float64 // meters per canvas pixel
}

func projectionOf(area domain.BoundingBox, bounds image.Rectangle) projection {
	west, south := mercator(area.MinLongitude, area.MinLatitude)
	east, north := mercator(area.MaxLongitude, area.MaxLatitude)
	return projection{
		west: west, south: south, east: east, north: north,
		width: bounds.Dx(), height: bounds.Dy(),
		resolution: (east - west) / float64(bounds.Dx()),
	}
}

// point is where a coordinate falls on the canvas, in pixels from its
// north-west corner. It may fall outside the canvas: features reach past
// the area, and the drawing clips them.
func (p projection) point(coordinate domain.Coordinate) (x, y float64) {
	projectedX, projectedY := mercator(coordinate.Longitude, coordinate.Latitude)
	return (projectedX - p.west) / (p.east - p.west) * float64(p.width),
		(p.north - projectedY) / (p.north - p.south) * float64(p.height)
}

// mercator projects a longitude and latitude to EPSG:3857 meters, with the
// latitude held to the edge of what Web Mercator covers.
func mercator(longitude, latitude float64) (x, y float64) {
	latitude = math.Min(math.Max(latitude, -domain.MaxMercatorLatitude), domain.MaxMercatorLatitude)
	return earthRadiusMeters * longitude * math.Pi / 180,
		earthRadiusMeters * math.Log(math.Tan(math.Pi/4+latitude*math.Pi/360))
}

// topZoom is the most detailed tile level worth writing for a canvas of
// the given resolution: the first level whose pixels are at least as fine
// as the canvas pixels, held to [minZoom, maxZoom]. A tile pixel at level
// z covers EquatorResolution/2^z meters of the Mercator plane — the same
// plane the canvas resolution is measured on — so the level follows from
// the canvas alone. The slice reads the levels a file offers and clamps
// its choice to them, so a base map that stops short of maxZoom is read
// exactly like any other.
func topZoom(projection projection) int {
	zoom := int(math.Ceil(math.Log2(domain.EquatorResolution / projection.resolution)))
	return min(maxZoom, max(minZoom, zoom))
}

// writeMBTiles cuts the canvas into tiles of every level from minZoom to
// the top level its resolution is worth (topZoom) and writes them, with
// the metadata, as an MBTiles database at path. Tile rows are counted from
// the south (TMS), as MBTiles stores them; the declared bounds are the
// exact extent of the most detailed level's tiles, which is the area the
// file really has data for.
func writeMBTiles(ctx context.Context, path string, canvas *image.RGBA, projection projection, request domain.ComposeRequest) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return failed("writing the base map", err)
	}
	dsn := (&url.URL{Scheme: "file", Path: absolute}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return failed("writing the base map", err)
	}
	defer db.Close()
	// One connection: the pragmas and the transaction below are per
	// connection, and there is only one writer anyway.
	db.SetMaxOpenConns(1)

	// The file is a temporary one, published by rename only once complete,
	// so no journal or synchronous writes are needed to protect it.
	for _, statement := range []string{
		`PRAGMA journal_mode = OFF`,
		`PRAGMA synchronous = OFF`,
		`CREATE TABLE metadata (name text, value text)`,
		`CREATE TABLE tiles (zoom_level integer, tile_column integer, tile_row integer, tile_data blob)`,
		`CREATE UNIQUE INDEX tile_index ON tiles (zoom_level, tile_column, tile_row)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return writeError(ctx, err)
		}
	}

	transaction, err := db.BeginTx(ctx, nil)
	if err != nil {
		return writeError(ctx, err)
	}
	defer transaction.Rollback()

	top := topZoom(projection)
	if err := insertMetadata(ctx, transaction, request, top); err != nil {
		return err
	}
	if err := insertTiles(ctx, transaction, canvas, projection, request.Area, top); err != nil {
		return err
	}
	if err := transaction.Commit(); err != nil {
		return writeError(ctx, err)
	}
	return nil
}

// insertMetadata writes the MBTiles metadata: the name and attribution of
// the request, the format and levels of the tiles, and the bounds and
// center the registry reads back. top is the most detailed level written:
// the bounds are the extent of its tiles, and the center zoom is held to
// the levels the file has.
func insertMetadata(ctx context.Context, transaction *sql.Tx, request domain.ComposeRequest, top int) error {
	bounds := request.Area.TileRange(top)[0].Bounds()
	metadata := [][2]string{
		{"name", request.Name},
		{"format", "png"},
		{"bounds", number(bounds.MinLongitude) + "," + number(bounds.MinLatitude) + "," +
			number(bounds.MaxLongitude) + "," + number(bounds.MaxLatitude)},
		{"center", number((request.Area.MinLongitude+request.Area.MaxLongitude)/2) + "," +
			number((request.Area.MinLatitude+request.Area.MaxLatitude)/2) + "," + strconv.Itoa(min(13, top))},
		{"minzoom", strconv.Itoa(minZoom)},
		{"maxzoom", strconv.Itoa(top)},
	}
	if request.Attribution != "" {
		metadata = append(metadata, [2]string{"attribution", request.Attribution})
	}
	for _, entry := range metadata {
		if _, err := transaction.ExecContext(ctx,
			`INSERT INTO metadata (name, value) VALUES (?, ?)`, entry[0], entry[1]); err != nil {
			return writeError(ctx, err)
		}
	}
	return nil
}

// cutTile is one tile cut from the canvas, on its way into the database.
type cutTile struct {
	zoom, x, y int
	data       []byte
	err        error
}

// insertTiles cuts and inserts every tile covering area, from minZoom to
// top. Cutting and encoding the tiles is the slow part of a build —
// thousands of PNGs — so it runs on several goroutines; the inserts stay
// on this one, in the one transaction. The order tiles land in the file
// is not promised, and nothing reads it.
func insertTiles(ctx context.Context, transaction *sql.Tx, canvas *image.RGBA, projection projection, area domain.BoundingBox, top int) error {
	ctx, stopCutting := context.WithCancel(ctx)
	defer stopCutting()

	insert, err := transaction.PrepareContext(ctx,
		`INSERT INTO tiles (zoom_level, tile_column, tile_row, tile_data) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return writeError(ctx, err)
	}
	defer insert.Close()

	pyramid := pyramidOf(canvas)
	jobs := make(chan domain.TileID)
	cut := make(chan cutTile)
	workers := min(8, max(1, runtime.NumCPU()))
	var cutting sync.WaitGroup
	for range workers {
		cutting.Add(1)
		go func() {
			defer cutting.Done()
			for job := range jobs {
				data, err := pyramid.tilePNG(projection, job.Level, job.X, job.Y)
				select {
				case cut <- cutTile{zoom: job.Level, x: job.X, y: job.Y, data: data, err: err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for zoom := minZoom; zoom <= top; zoom++ {
			tiles := area.TileRange(zoom)[0]
			for y := tiles.MinY; y <= tiles.MaxY; y++ {
				for x := tiles.MinX; x <= tiles.MaxX; x++ {
					select {
					case jobs <- domain.TileID{Level: zoom, X: x, Y: y}:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	go func() {
		cutting.Wait()
		close(cut)
	}()

	for tile := range cut {
		if tile.err != nil {
			return failed("cutting the base map tiles", tile.err)
		}
		// MBTiles counts tile rows from the south (TMS).
		row := (1 << tile.zoom) - 1 - tile.y
		if _, err := insert.ExecContext(ctx, tile.zoom, tile.x, row, tile.data); err != nil {
			return writeError(ctx, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return interrupted(err)
	}
	return nil
}

// writeError is the error of a database step: the interruption when the
// context is what stopped it, a build failure otherwise.
func writeError(ctx context.Context, cause error) error {
	if ctx.Err() != nil {
		return interrupted(ctx.Err())
	}
	return failed("writing the base map", cause)
}

// number writes a float without an exponent, at full precision: the bounds
// metadata must not round the declared area smaller than the tiles.
func number(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}

// failed wraps a step of the build that could not be done.
func failed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataBuildFailed, step, cause)
}
