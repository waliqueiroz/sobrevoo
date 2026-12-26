package domain

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/scene_catalog.go -package mockdomain . SceneCatalog
//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/vector_source.go -package mockdomain . VectorSource
//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/raster_processor.go -package mockdomain . RasterProcessor
//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/base_map_composer.go -package mockdomain . BaseMapComposer

import (
	"context"
	"fmt"
	"math"
	"math/bits"
	"sort"
	"strings"
	"time"
)

// SceneCatalog finds satellite scenes that may cover an area. This is one of
// the ports behind "geodata build", the one command that downloads open data
// — and only when the user explicitly runs it; no other command reaches the
// network. Concrete implementations live in internal/infra/outbound.
type SceneCatalog interface {
	// FindScenes returns the scenes intersecting area whose cloud cover is
	// at most maxCloudPercent, in no promised order (SelectScenes decides
	// which of them to use). A failure to reach the catalog, or to read its
	// answer, is ErrGeoDataDownloadFailed.
	FindScenes(ctx context.Context, area BoundingBox, maxCloudPercent float64) ([]SatelliteScene, error)
}

// VectorSource fetches the map features (roads, water, place names) of an
// area, for drawing over satellite imagery or a hillshade. The features are
// rendered by this tool itself — ready-made map tiles are never downloaded.
// Concrete implementations live in internal/infra/outbound.
type VectorSource interface {
	// Features returns every feature of area the source knows. Getting
	// them can take long (a download of hundreds of megabytes, then reading
	// it), so progress is called with each step the source goes through,
	// and with how far a transfer got, as it goes; it may be nil. A failure
	// to reach the source, or to read its answer, is
	// ErrGeoDataDownloadFailed; a stopped context is
	// ErrGeoDataBuildInterrupted.
	Features(ctx context.Context, area BoundingBox, progress func(GeoDataBuildProgress)) ([]VectorFeature, error)
}

// RasterProcessor does the raster work of a build with an external tool the
// user installs (GDAL), the same way VideoEncoder uses the user's ffmpeg:
// the tool is detected at run time, and whoever never runs "geodata build"
// never needs it. Concrete implementations live in internal/infra/outbound.
//
// Every method that writes a file publishes it whole or not at all: the
// destination is only ever replaced by a complete file (a temporary file in
// the same directory, renamed over it), so a failed or interrupted build
// never leaves a truncated file where a registered source points.
type RasterProcessor interface {
	// Probe says whether the external tool is there and can do the work.
	// When it cannot, the error is ErrRasterToolUnavailable, saying what is
	// missing and how to install it. A build probes before downloading
	// anything, so a missing tool is refused early.
	Probe(ctx context.Context) (RasterToolInfo, error)

	// WarpImagery downloads the imagery of scenes (mosaicking them when
	// there are two) and warps it onto the Web Mercator canvas of area,
	// writing a PNG to destination. The scenes come in preference order —
	// SelectScenes returns the least cloudy first — and where two of them
	// overlap, the earlier (less cloudy) one is what shows.
	WarpImagery(ctx context.Context, scenes []SatelliteScene, area BoundingBox, destination string) error

	// Hillshade shades the elevation file at elevationPath and warps the
	// shading onto the Web Mercator canvas of area, writing a PNG to
	// destination.
	Hillshade(ctx context.Context, elevationPath string, area BoundingBox, destination string) error

	// CropElevation downloads the elevation data covering area and writes it
	// to destination as a geographic GeoTIFF the elevation reader accepts.
	CropElevation(ctx context.Context, area BoundingBox, destination string) error
}

// BaseMapComposer draws the map features over a base image and writes the
// result as a tiled base map file. Concrete implementations live in
// internal/infra/outbound.
type BaseMapComposer interface {
	// Compose writes the base map described by request to
	// request.Destination, publishing it whole or not at all, the same way
	// RasterProcessor publishes its files.
	Compose(ctx context.Context, request ComposeRequest) error
}

// BuildStyle is what the base map of a build looks like.
type BuildStyle string

const (
	// BuildStyleHybrid is satellite imagery with roads, water and place
	// names drawn over it.
	BuildStyleHybrid BuildStyle = "hybrid"

	// BuildStyleSatellite is satellite imagery alone, nothing drawn over it.
	BuildStyleSatellite BuildStyle = "satellite"

	// BuildStyleMap is a street map drawn over a shaded relief, without
	// satellite imagery.
	BuildStyleMap BuildStyle = "map"
)

// BuildTarget is which of the two files a build makes.
type BuildTarget string

const (
	// BuildTargetBoth builds the base map and the elevation.
	BuildTargetBoth BuildTarget = "both"

	// BuildTargetBaseMap builds only the base map.
	BuildTargetBaseMap BuildTarget = "base-map"

	// BuildTargetElevation builds only the elevation.
	BuildTargetElevation BuildTarget = "elevation"
)

// IncludesBaseMap reports whether the target builds the base map.
func (t BuildTarget) IncludesBaseMap() bool {
	return t == BuildTargetBoth || t == BuildTargetBaseMap
}

// IncludesElevation reports whether the target builds the elevation.
func (t BuildTarget) IncludesElevation() bool {
	return t == BuildTargetBoth || t == BuildTargetElevation
}

// LabelMode is whether place names are drawn on the base map.
type LabelMode string

const (
	// LabelModePlaces draws the names of places.
	LabelModePlaces LabelMode = "places"

	// LabelModeNone draws no place names.
	LabelModeNone LabelMode = "none"
)

// ImagerySource is where the satellite imagery of the detail base map
// comes from. The surroundings map always uses Sentinel-2: it covers
// everything the default flight sees, which crosses CBERS-4A scene edges
// often, and is seen from far away, where 2 m imagery does not show
// (021-cbers-imagery).
type ImagerySource string

const (
	// ImagerySentinel is Sentinel-2 L2A imagery (10 m) from the Earth
	// Search STAC catalog: the default, and what every build used before
	// stage 21.
	ImagerySentinel ImagerySource = "sentinel"

	// ImageryCBERS is CBERS-4A/WPM fused imagery (2 m) from the INPE STAC
	// catalog, colour-corrected by the composer. It only covers South
	// America and its published archive is sparse, so it is an explicit
	// option, never the default: without a usable scene the detail map
	// falls back to Sentinel-2, declared in the summary and the origin.
	ImageryCBERS ImagerySource = "cbers"
)

// GeoDataBuildRequest asks for a base map and/or elevation covering a track,
// built from open data and registered under Name (the base map) and
// Name+"-elevation" (the elevation). Build it with NewGeoDataBuildRequest,
// which checks every field.
type GeoDataBuildRequest struct {
	Name   string
	Style  BuildStyle
	Target BuildTarget
	Labels LabelMode

	// Imagery is the satellite imagery source of the detail base map.
	Imagery ImagerySource

	// MarginMeters is how far beyond the track's own bounding box the built
	// area reaches, on every side.
	MarginMeters float64

	// MaxCloudPercent is the most cloud cover a satellite scene may have to
	// be used, from 0 to 100.
	MaxCloudPercent float64

	// Force replaces files and registry entries that are already there,
	// instead of refusing when the name is used or the area is covered.
	Force bool
}

// NewGeoDataBuildRequest checks a build request: the name must be usable as
// a registry name and as a file name, the style, target and label mode must
// be known ones, the margin must not be negative, and the cloud limit must
// be a percentage. Every refusal is ErrInvalidBuildRequest, saying what is
// wrong and what is accepted.
func NewGeoDataBuildRequest(name string, style BuildStyle, target BuildTarget, labels LabelMode, imagery ImagerySource, marginMeters, maxCloudPercent float64, force bool) (GeoDataBuildRequest, error) {
	if strings.TrimSpace(name) == "" {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: the name must not be empty", ErrInvalidBuildRequest)
	}
	if name != strings.TrimSpace(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: the name %q cannot be used as a file name; it must not contain path separators or surrounding spaces", ErrInvalidBuildRequest, name)
	}
	switch style {
	case BuildStyleHybrid, BuildStyleSatellite, BuildStyleMap:
	default:
		return GeoDataBuildRequest{}, fmt.Errorf("%w: unknown style %q, expected %q, %q or %q", ErrInvalidBuildRequest, style, BuildStyleHybrid, BuildStyleSatellite, BuildStyleMap)
	}
	switch target {
	case BuildTargetBoth, BuildTargetBaseMap, BuildTargetElevation:
	default:
		return GeoDataBuildRequest{}, fmt.Errorf("%w: unknown target %q, expected %q, %q or %q", ErrInvalidBuildRequest, target, BuildTargetBoth, BuildTargetBaseMap, BuildTargetElevation)
	}
	switch labels {
	case LabelModePlaces, LabelModeNone:
	default:
		return GeoDataBuildRequest{}, fmt.Errorf("%w: unknown labels %q, expected %q or %q", ErrInvalidBuildRequest, labels, LabelModePlaces, LabelModeNone)
	}
	switch imagery {
	case ImagerySentinel, ImageryCBERS:
	default:
		return GeoDataBuildRequest{}, fmt.Errorf("%w: unknown imagery %q, expected %q or %q", ErrInvalidBuildRequest, imagery, ImagerySentinel, ImageryCBERS)
	}
	// CBERS-4A is imagery: asking for it where no imagery goes — the map
	// style, or a build of only the elevation — is refused instead of
	// silently ignored, so nobody believes they got the 2 m detail they
	// asked for when the build never had a place to put it.
	if imagery == ImageryCBERS && style == BuildStyleMap {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: --imagery cbers does not apply to the map style, which uses no satellite imagery; use the hybrid or satellite style, or drop --imagery", ErrInvalidBuildRequest)
	}
	if imagery == ImageryCBERS && !target.IncludesBaseMap() {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: --imagery cbers does not apply when only the elevation is built; build the base map too, or drop --imagery", ErrInvalidBuildRequest)
	}
	if math.IsNaN(marginMeters) || math.IsInf(marginMeters, 0) || marginMeters < 0 {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: the margin %v m is not valid, it must be zero or more", ErrInvalidBuildRequest, marginMeters)
	}
	if math.IsNaN(maxCloudPercent) || math.IsInf(maxCloudPercent, 0) || maxCloudPercent < 0 || maxCloudPercent > 100 {
		return GeoDataBuildRequest{}, fmt.Errorf("%w: the maximum cloud cover %v%% is not valid, it must be from 0 to 100", ErrInvalidBuildRequest, maxCloudPercent)
	}

	return GeoDataBuildRequest{
		Name:            name,
		Style:           style,
		Target:          target,
		Labels:          labels,
		Imagery:         imagery,
		MarginMeters:    marginMeters,
		MaxCloudPercent: maxCloudPercent,
		Force:           force,
	}, nil
}

// BaseMapName is the registry name of the built base map.
func (r GeoDataBuildRequest) BaseMapName() string {
	return r.Name
}

// ElevationName is the registry name of the built elevation.
func (r GeoDataBuildRequest) ElevationName() string {
	return r.Name + "-elevation"
}

// SurroundingsName is the registry name of the built surroundings map: the
// coarser base map of everything the default flight sees beyond the
// detail area, for the opening and closing frames. Inside the detail area
// the base map under BaseMapName wins (SelectSource prefers the smaller
// source), so the flight near the track reads the same detail as before.
func (r GeoDataBuildRequest) SurroundingsName() string {
	return r.Name + "-surroundings"
}

// EnsureSurroundingsNameFree refuses, unless the request forces it, a
// build whose surroundings map would take a name already registered, with
// ErrDataSourceNameAlreadyUsed, the same refusal EnsureNoConflicts gives
// for the other names. Only a build that makes a surroundings map asks.
func (r GeoDataBuildRequest) EnsureSurroundingsNameFree(registered []GeoDataSource) error {
	if r.Force {
		return nil
	}
	for _, source := range registered {
		if source.Name == r.SurroundingsName() {
			return fmt.Errorf("%w: %q is already registered; choose another name or re-run with --force to replace it", ErrDataSourceNameAlreadyUsed, source.Name)
		}
	}
	return nil
}

// maxBuildAreaSquareKilometers is the largest area one build makes data
// for. The area is not only the track grown by the margin but also
// everything the camera of "fly" sees with its default settings
// (BuildArea), and the opening and closing frames show the whole track
// from far enough to frame it: the area grows with the track, to some
// 30,000 square kilometers for a ride whose bounding box is 18 km across.
// The limit keeps the runs and rides the tool is for — stories of a run
// or a bike ride — inside it, and refuses what would download and tile a
// small country.
const maxBuildAreaSquareKilometers = 100000

// BuildArea is the area a build makes data for: margin — the track grown
// by the margin — together with view, the area a flight planned with the
// default camera sees (CameraPlan.AreaOfInterest), so "fly" with its
// defaults finds every tile and elevation it needs in what one build made.
// An empty view, from a plan with no frames, leaves margin as it is. A view
// crossing the antimeridian is refused with ErrInvalidBuildRequest, the
// same as a margin that would cross it.
func BuildArea(margin, view BoundingBox) (BoundingBox, error) {
	if view == (BoundingBox{}) {
		return margin, nil
	}
	if view.CrossesAntimeridian || margin.CrossesAntimeridian {
		return BoundingBox{}, fmt.Errorf("%w: the area the flight sees crosses the antimeridian, which geodata build does not support", ErrInvalidBuildRequest)
	}
	return BoundingBox{
		MinLatitude:  math.Min(margin.MinLatitude, view.MinLatitude),
		MaxLatitude:  math.Max(margin.MaxLatitude, view.MaxLatitude),
		MinLongitude: math.Min(margin.MinLongitude, view.MinLongitude),
		MaxLongitude: math.Max(margin.MaxLongitude, view.MaxLongitude),
	}, nil
}

// EnsureAreaWithinLimit refuses an area larger than a build makes data
// for, with ErrInvalidBuildRequest, before anything is downloaded.
func (r GeoDataBuildRequest) EnsureAreaWithinLimit(area BoundingBox) error {
	width, height := area.Extent()
	if width*height <= maxBuildAreaSquareKilometers {
		return nil
	}
	return fmt.Errorf("%w: the area to build, the track with its margin and what the flight sees, is about %.0f square kilometers (%.0f by %.0f km), more than the %d a build makes; split the track",
		ErrInvalidBuildRequest, width*height, width, height, maxBuildAreaSquareKilometers)
}

// EnsureNoConflicts refuses a build that would step on what is already
// registered, unless the request forces it: a name the build would register
// that is already used (ErrDataSourceNameAlreadyUsed), or an available
// source of a requested type that already covers the whole area
// (ErrGeoDataAlreadyCovered). registered is every registry entry — a name
// is used even when its file is gone — and available is the subset whose
// file is still there, the only ones that can cover anything. Names and
// types the target does not build are not checked.
func (r GeoDataBuildRequest) EnsureNoConflicts(area BoundingBox, registered, available []GeoDataSource) error {
	if r.Force {
		return nil
	}

	names := make([]string, 0, 2)
	if r.Target.IncludesBaseMap() {
		names = append(names, r.BaseMapName())
	}
	if r.Target.IncludesElevation() {
		names = append(names, r.ElevationName())
	}
	for _, name := range names {
		for _, source := range registered {
			if source.Name == name {
				return fmt.Errorf("%w: %q is already registered; choose another name or re-run with --force to replace it", ErrDataSourceNameAlreadyUsed, name)
			}
		}
	}

	for _, source := range available {
		wanted := (source.Type == DataTypeBaseMap && r.Target.IncludesBaseMap()) ||
			(source.Type == DataTypeElevation && r.Target.IncludesElevation())
		if wanted && source.BoundingBox.ContainsBox(area) {
			return fmt.Errorf("%w: %q already covers this area; re-run with --force to build it anyway", ErrGeoDataAlreadyCovered, source.Name)
		}
	}

	return nil
}

// EnsureDestinationsFree refuses a build whose destination files are
// already there, unless the request forces it: existing holds the
// destination paths of the requested target that are already on disk — a
// file an earlier build left behind after its registry entry was removed,
// say, which no name or coverage check can see. Without --force it is
// never overwritten in silence (ErrGeoDataAlreadyCovered, the refusal of
// FR-009); with --force, replacing it is exactly what was asked.
func (r GeoDataBuildRequest) EnsureDestinationsFree(existing []string) error {
	if r.Force || len(existing) == 0 {
		return nil
	}
	return fmt.Errorf("%w: the file %q already exists; choose another name or re-run with --force to replace it",
		ErrGeoDataAlreadyCovered, existing[0])
}

// BaseMapAttribution is the credit line the built base map carries, for what
// its style is made of: the satellite scenes (with their years), the map
// features, and — for the map style — the elevation the relief is shaded
// from. The imagery credit follows the scenes actually used, not the
// source asked for, so a detail map that fell back to Sentinel-2 credits
// Sentinel-2.
func (r GeoDataBuildRequest) BaseMapAttribution(scenes []SatelliteScene) string {
	var parts []string
	if r.Style != BuildStyleMap && len(scenes) > 0 {
		parts = append(parts, imageryAttribution(scenes))
	}
	if r.Style != BuildStyleSatellite {
		parts = append(parts, "© OpenStreetMap contributors")
	}
	if r.Style == BuildStyleMap {
		parts = append(parts, elevationAttribution)
	}
	return strings.Join(parts, "; ")
}

// BaseMapOrigin is the provenance recorded on the registered base map: what
// it was built from, in the words "geodata list" shows. It names the source
// of the scenes actually used; when CBERS-4A was asked for and the detail
// fell back to Sentinel-2, it says so, so the registry never claims an
// imagery the map does not have.
func (r GeoDataBuildRequest) BaseMapOrigin(scenes []SatelliteScene) string {
	if r.Style == BuildStyleMap {
		return "built by geodata build: OpenStreetMap + Copernicus DEM GLO-30 hillshade (map)"
	}
	origin := "built by geodata build: " + imageryName(scenes) + " " + sceneList(scenes)
	if r.Style != BuildStyleSatellite {
		origin += " + OpenStreetMap"
	}
	origin += " (" + string(r.Style) + ")"
	if r.Imagery == ImageryCBERS && scenesImagery(scenes) != ImageryCBERS {
		origin += "; CBERS-4A was asked for, but no usable scene covered the detail area"
	}
	return origin
}

// SurroundingsAttribution is the credit line of the surroundings map: the
// satellite scenes, or for the map style the elevation the relief is
// shaded from. No map features are drawn on it, so OpenStreetMap is not
// credited there.
func (r GeoDataBuildRequest) SurroundingsAttribution(scenes []SatelliteScene) string {
	if r.Style == BuildStyleMap || len(scenes) == 0 {
		return elevationAttribution
	}
	return imageryAttribution(scenes)
}

// SurroundingsOrigin is the provenance recorded on the registered
// surroundings map.
func (r GeoDataBuildRequest) SurroundingsOrigin(scenes []SatelliteScene) string {
	if r.Style == BuildStyleMap {
		return "built by geodata build: Copernicus DEM GLO-30 hillshade (map surroundings)"
	}
	return "built by geodata build: " + imageryName(scenes) + " " + sceneList(scenes) + " (" + string(r.Style) + " surroundings)"
}

// scenesImagery is the imagery source of scenes: the source of the first
// one, Sentinel-2 when there are none or the source is unset (a scene built
// before stage 21, or by hand in a test).
func scenesImagery(scenes []SatelliteScene) ImagerySource {
	if len(scenes) > 0 && scenes[0].Imagery == ImageryCBERS {
		return ImageryCBERS
	}
	return ImagerySentinel
}

// imageryName is how summaries and origins name the imagery of scenes.
func imageryName(scenes []SatelliteScene) string {
	if scenesImagery(scenes) == ImageryCBERS {
		return "CBERS-4A"
	}
	return "Sentinel-2"
}

// imageryAttribution is the credit line of the imagery of scenes: the
// Copernicus credit with the scene years for Sentinel-2, the INPE credit
// the CC BY 4.0 licence of the CBERS-4A product asks for.
func imageryAttribution(scenes []SatelliteScene) string {
	if scenesImagery(scenes) == ImageryCBERS {
		return "Imagem CBERS-4A/WPM © INPE (CC BY 4.0)"
	}
	return "Contains modified Copernicus Sentinel data " + sceneYears(scenes)
}

// ElevationOrigin is the provenance recorded on the registered elevation.
func (r GeoDataBuildRequest) ElevationOrigin() string {
	return "built by geodata build: " + elevationAttribution
}

// elevationAttribution credits the elevation data a build downloads.
const elevationAttribution = "Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus"

// sceneList names the scenes with their dates: "S2A_... 2026-11-30", or two
// of them separated by a comma. A mosaic of more scenes is summed up
// instead, "mosaic of 9 scenes, 2026-06-21 to 2026-10-16", so the origin
// "geodata list" shows stays one readable line.
func sceneList(scenes []SatelliteScene) string {
	if len(scenes) > 2 {
		first, last := sceneDates(scenes)
		return fmt.Sprintf("mosaic of %d scenes, %s to %s", len(scenes), first.Format("2006-01-02"), last.Format("2006-01-02"))
	}
	named := make([]string, len(scenes))
	for i, scene := range scenes {
		named[i] = scene.ID + " " + scene.Date.Format("2006-01-02")
	}
	return strings.Join(named, ", ")
}

// SceneListing is how progress names the imagery being warped: the one
// scene, or the scenes as sceneList sums them up.
func SceneListing(scenes []SatelliteScene) string {
	if len(scenes) == 1 {
		return scenes[0].ID
	}
	return sceneList(scenes)
}

// sceneDates is the earliest and the latest date of the scenes.
func sceneDates(scenes []SatelliteScene) (first, last time.Time) {
	for i, scene := range scenes {
		if i == 0 || scene.Date.Before(first) {
			first = scene.Date
		}
		if i == 0 || scene.Date.After(last) {
			last = scene.Date
		}
	}
	return first, last
}

// sceneYears is the distinct years of the scenes, in order: "2026", or
// "2025, 2026" for a mosaic across a new year.
func sceneYears(scenes []SatelliteScene) string {
	var years []string
	seen := make(map[int]bool)
	for _, scene := range scenes {
		if year := scene.Date.Year(); !seen[year] {
			seen[year] = true
			years = append(years, fmt.Sprintf("%d", year))
		}
	}
	sort.Strings(years)
	return strings.Join(years, ", ")
}

// SatelliteScene is one satellite scene a catalog offered: its identity, when it was
// taken, how cloudy it is, where its imagery is, and the area it covers.
type SatelliteScene struct {
	ID   string
	Date time.Time

	// Imagery is the source the scene came from.
	Imagery ImagerySource

	// CloudCoverPercent is how much of the scene cloud covers.
	// CloudCoverEstimated says it is an estimate — CBERS-4A scenes carry
	// no cloud metadata in the INPE catalog, so theirs is estimated from
	// the thumbnail the catalog publishes — and not a measured value.
	CloudCoverPercent   float64
	CloudCoverEstimated bool

	ImageURL string

	// Footprint is the bounding box of the scene: a quick pre-filter for
	// coverage, never the coverage itself — a scene is a rotated strip, so
	// the corners of its box can hold no imagery at all.
	Footprint BoundingBox

	// Outline is the actual footprint of the scene, the polygon (or
	// polygons) its imagery really covers. Empty when the catalog gave no
	// geometry; then the Footprint box itself stands for the outline.
	Outline []FootprintPolygon
}

// FootprintPolygon is one polygon of a scene footprint: the ring of its
// outer edge and the rings of any holes in it. A ring is a list of
// coordinates, closed back on itself or not — the last point joins the
// first either way.
type FootprintPolygon struct {
	Outer []Coordinate
	Holes [][]Coordinate
}

// maxMosaicScenes is the most scenes one build mosaics. A Sentinel-2
// scene is about 110 by 110 km, so the largest area a build makes
// (maxBuildAreaSquareKilometers, some 316 km on a side) takes three or
// four of them on each side, more where the footprints are only strips.
const maxMosaicScenes = 25

// SelectScenes chooses the scenes to build the imagery of area from: the
// least cloudy one whose footprint covers the whole area; failing that, two
// complementary ones whose footprints together cover it, preferring the
// least cloudy scenes; failing that, a mosaic of up to maxMosaicScenes,
// chosen greedily — each step takes the scene that covers the most of what
// is still uncovered, the less cloudy one on a tie — and returned least
// cloudy first, so it paints over the others where they overlap; failing
// that, nil — the caller reports ErrNoSceneFound. The given slice is left
// as it was.
//
// Coverage is judged on the outline of each scene, not on its bounding
// box: the box only pre-filters, and a scene whose box contains the area
// but whose rotated strip misses a corner of it does not cover it.
func SelectScenes(scenes []SatelliteScene, area BoundingBox) []SatelliteScene {
	ordered := make([]SatelliteScene, len(scenes))
	copy(ordered, scenes)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].CloudCoverPercent != ordered[j].CloudCoverPercent {
			return ordered[i].CloudCoverPercent < ordered[j].CloudCoverPercent
		}
		// Equal cloud — common with the estimated cloud of CBERS-4A
		// scenes, where several scenes estimate at zero — prefers the
		// most recent scene.
		if !ordered[i].Date.Equal(ordered[j].Date) {
			return ordered[i].Date.After(ordered[j].Date)
		}
		return ordered[i].ID < ordered[j].ID
	})

	// An area crossing the antimeridian has no plain outline test — the
	// build refuses such an area before selecting scenes — so only the
	// bounding boxes speak there.
	if area.CrossesAntimeridian {
		for _, scene := range ordered {
			if scene.Footprint.ContainsBox(area) {
				return []SatelliteScene{scene}
			}
		}
		return nil
	}

	// grids caches, per scene, which points of the coverage grid its
	// outline holds, so the pair and mosaic searches do not test the same
	// outline against the same points again and again.
	grid := newCoverageGrid(area)
	grids := make([]coverageBits, len(ordered))
	gridOf := func(i int) coverageBits {
		if grids[i] == nil {
			grids[i] = ordered[i].coverageBits(grid)
		}
		return grids[i]
	}

	for i, scene := range ordered {
		if scene.Footprint.ContainsBox(area) && grid.allCovered(gridOf(i)) {
			return []SatelliteScene{scene}
		}
	}
	// Pairs are only looked for among the least cloudy scenes: a large
	// area can bring hundreds of scenes, and trying every pair of them
	// would take far longer than the mosaic that follows.
	candidates := min(len(ordered), maxPairCandidates)
	for i := 0; i < candidates; i++ {
		for j := i + 1; j < candidates; j++ {
			if !togetherCover(ordered[i].Footprint, ordered[j].Footprint, area) {
				continue
			}
			if grid.togetherCovered(gridOf(i), gridOf(j)) {
				return []SatelliteScene{ordered[i], ordered[j]}
			}
		}
	}
	return mosaicScenes(ordered, grid, gridOf)
}

// maxPairCandidates is how many of the least cloudy scenes SelectScenes
// tries in pairs before it builds a mosaic.
const maxPairCandidates = 50

// mosaicScenes is the greedy mosaic of SelectScenes: ordered is least
// cloudy first, and gridOf says which points of grid each scene holds. It
// is nil when maxMosaicScenes scenes still leave a point uncovered.
func mosaicScenes(ordered []SatelliteScene, grid coverageGrid, gridOf func(int) coverageBits) []SatelliteScene {
	covered := grid.empty()
	var chosen []int
	used := make([]bool, len(ordered))
	for len(chosen) < maxMosaicScenes && !grid.allCovered(covered) {
		best, bestGain := -1, 0
		for i := range ordered {
			if used[i] {
				continue
			}
			// ordered is least cloudy first, so only a strictly larger gain
			// takes the place of the scene already found
			if gain := covered.gain(gridOf(i)); gain > bestGain {
				best, bestGain = i, gain
			}
		}
		if best < 0 {
			return nil
		}
		used[best] = true
		chosen = append(chosen, best)
		covered.add(gridOf(best))
	}
	if !grid.allCovered(covered) {
		return nil
	}
	sort.Ints(chosen)
	mosaic := make([]SatelliteScene, len(chosen))
	for i, index := range chosen {
		mosaic[i] = ordered[index]
	}
	return mosaic
}

// The coverage grid of an area is cut into steps of about
// coverageGridStepMeters on each axis, and every grid point, the corners
// and edges of the area included, has to fall inside the outlines for the
// scenes to cover the area. A footprint edge crossing the area leaves grid
// points outside it, so the most that can slip through is a gap narrower
// than one step, at the very edge of the imagery. The number of steps on
// an axis is held between minCoverageGridIntervals, so a small area is
// still tested closely, and maxCoverageGridIntervals, which bounds the
// cost: at the largest area a build makes (about 316 km on a side) a step
// is about 310 m.
const (
	coverageGridStepMeters   = 250
	minCoverageGridIntervals = 128
	maxCoverageGridIntervals = 1024
)

// coverageGrid is the grid of points coverage is tested on: rows+1 by
// columns+1 points, evenly spread over area.
type coverageGrid struct {
	area          BoundingBox
	rows, columns int
}

func newCoverageGrid(area BoundingBox) coverageGrid {
	width, height := area.Extent()
	intervals := func(kilometers float64) int {
		n := int(math.Ceil(kilometers * 1000 / coverageGridStepMeters))
		return min(maxCoverageGridIntervals, max(minCoverageGridIntervals, n))
	}
	return coverageGrid{area: area, rows: intervals(height), columns: intervals(width)}
}

func (g coverageGrid) points() int {
	return (g.rows + 1) * (g.columns + 1)
}

// coverageBits says, one bit per point of a coverageGrid, which points are
// held.
type coverageBits []uint64

func (g coverageGrid) empty() coverageBits {
	return make(coverageBits, (g.points()+63)/64)
}

func (b coverageBits) set(point int) {
	b[point/64] |= 1 << (point % 64)
}

// add marks as held every point other holds.
func (b coverageBits) add(other coverageBits) {
	for i := range b {
		b[i] |= other[i]
	}
}

// gain is how many points other holds that b does not.
func (b coverageBits) gain(other coverageBits) int {
	count := 0
	for i := range b {
		count += bits.OnesCount64(other[i] &^ b[i])
	}
	return count
}

// allCovered reports whether every point of the grid is held.
func (g coverageGrid) allCovered(held coverageBits) bool {
	return g.count(held, nil) == g.points()
}

// togetherCovered reports whether every point of the grid is held by at
// least one of the two.
func (g coverageGrid) togetherCovered(first, second coverageBits) bool {
	return g.count(first, second) == g.points()
}

// count is how many points of the grid first, or second when not nil,
// holds.
func (g coverageGrid) count(first, second coverageBits) int {
	count := 0
	for i := range first {
		word := first[i]
		if second != nil {
			word |= second[i]
		}
		count += bits.OnesCount64(word)
	}
	return count
}

// coverageBits says which points of grid the outline of the scene holds.
// Only the rows and columns inside the scene's bounding box are tested
// against the outline: most of a large area lies outside any one scene.
func (s SatelliteScene) coverageBits(grid coverageGrid) coverageBits {
	held := grid.empty()
	area := grid.area
	latitudeStep := (area.MaxLatitude - area.MinLatitude) / float64(grid.rows)
	longitudeStep := (area.MaxLongitude - area.MinLongitude) / float64(grid.columns)
	firstRow, lastRow, firstColumn, lastColumn := 0, grid.rows, 0, grid.columns
	if s.Footprint != (BoundingBox{}) && !s.Footprint.CrossesAntimeridian && latitudeStep > 0 && longitudeStep > 0 {
		// one step of slack on each side, so rounding never drops a point
		// on the edge of the box
		firstRow = max(firstRow, int(math.Floor((s.Footprint.MinLatitude-area.MinLatitude)/latitudeStep))-1)
		lastRow = min(lastRow, int(math.Ceil((s.Footprint.MaxLatitude-area.MinLatitude)/latitudeStep))+1)
		firstColumn = max(firstColumn, int(math.Floor((s.Footprint.MinLongitude-area.MinLongitude)/longitudeStep))-1)
		lastColumn = min(lastColumn, int(math.Ceil((s.Footprint.MaxLongitude-area.MinLongitude)/longitudeStep))+1)
	}
	for row := firstRow; row <= lastRow; row++ {
		latitude := area.MinLatitude + (area.MaxLatitude-area.MinLatitude)*float64(row)/float64(grid.rows)
		for column := firstColumn; column <= lastColumn; column++ {
			longitude := area.MinLongitude + (area.MaxLongitude-area.MinLongitude)*float64(column)/float64(grid.columns)
			if s.coversPoint(latitude, longitude) {
				held.set(row*(grid.columns+1) + column)
			}
		}
	}
	return held
}

// coversPoint reports whether the outline of the scene holds the point,
// boundary included. A scene without an outline is held to its bounding
// box.
func (s SatelliteScene) coversPoint(latitude, longitude float64) bool {
	if len(s.Outline) == 0 {
		return s.Footprint.Contains(latitude, longitude)
	}
	for _, polygon := range s.Outline {
		if !ringContains(polygon.Outer, latitude, longitude) {
			continue
		}
		inHole := false
		for _, hole := range polygon.Holes {
			if ringContains(hole, latitude, longitude) {
				inHole = true
				break
			}
		}
		if !inHole {
			return true
		}
	}
	return false
}

// ringContains reports whether the ring holds the point, boundary
// included: a point on an edge is in, any other is counted by the ray
// cast east from it.
func ringContains(ring []Coordinate, latitude, longitude float64) bool {
	if len(ring) < 3 {
		return false
	}
	inside := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		from, to := ring[j], ring[i]
		if (from.Latitude > latitude) != (to.Latitude > latitude) {
			crossing := from.Longitude +
				(latitude-from.Latitude)/(to.Latitude-from.Latitude)*(to.Longitude-from.Longitude)
			if longitude < crossing {
				inside = !inside
			}
		}
	}
	if inside {
		return true
	}
	// the ray cast leaves the boundary to chance, so a point it puts
	// outside is checked against every edge
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		if onSegment(ring[j], ring[i], latitude, longitude) {
			return true
		}
	}
	return false
}

// onSegment reports whether the point lies on the segment from–to, within
// a hair of it: coordinates off a catalog carry a few decimal places, so
// the tolerance only has to absorb their rounding.
func onSegment(from, to Coordinate, latitude, longitude float64) bool {
	const tolerance = 1e-9 // degrees, about a tenth of a millimeter
	// the box of the segment first: it is cheap, and rules out nearly
	// every segment of a ring for any one point
	if latitude < min(from.Latitude, to.Latitude)-tolerance ||
		latitude > max(from.Latitude, to.Latitude)+tolerance ||
		longitude < min(from.Longitude, to.Longitude)-tolerance ||
		longitude > max(from.Longitude, to.Longitude)+tolerance {
		return false
	}
	cross := (longitude-from.Longitude)*(to.Latitude-from.Latitude) -
		(latitude-from.Latitude)*(to.Longitude-from.Longitude)
	length := math.Hypot(to.Longitude-from.Longitude, to.Latitude-from.Latitude)
	return length != 0 && math.Abs(cross)/length <= tolerance
}

// togetherCover reports whether two footprints together cover area. The
// area is cut by every edge of the two footprints, and each resulting cell
// has to fall inside one of them — checking only corners would miss a gap
// in the middle.
func togetherCover(first, second, area BoundingBox) bool {
	if area.CrossesAntimeridian || first.CrossesAntimeridian || second.CrossesAntimeridian {
		return false
	}

	latitudes := []float64{area.MinLatitude, area.MaxLatitude}
	longitudes := []float64{area.MinLongitude, area.MaxLongitude}
	for _, footprint := range []BoundingBox{first, second} {
		latitudes = append(latitudes,
			clampBetween(footprint.MinLatitude, area.MinLatitude, area.MaxLatitude),
			clampBetween(footprint.MaxLatitude, area.MinLatitude, area.MaxLatitude))
		longitudes = append(longitudes,
			clampBetween(footprint.MinLongitude, area.MinLongitude, area.MaxLongitude),
			clampBetween(footprint.MaxLongitude, area.MinLongitude, area.MaxLongitude))
	}
	latitudes, longitudes = sortedUnique(latitudes), sortedUnique(longitudes)

	if len(latitudes) < 2 || len(longitudes) < 2 {
		// a degenerate area (a point, or a line along a parallel or a
		// meridian) has no cell to test; its middle stands for it
		latitude := (area.MinLatitude + area.MaxLatitude) / 2
		longitude := (area.MinLongitude + area.MaxLongitude) / 2
		return first.Contains(latitude, longitude) || second.Contains(latitude, longitude)
	}
	for i := 0; i+1 < len(latitudes); i++ {
		for j := 0; j+1 < len(longitudes); j++ {
			latitude := (latitudes[i] + latitudes[i+1]) / 2
			longitude := (longitudes[j] + longitudes[j+1]) / 2
			if !first.Contains(latitude, longitude) && !second.Contains(latitude, longitude) {
				return false
			}
		}
	}
	return true
}

// FeatureKind is what a map feature is.
type FeatureKind string

const (
	// FeatureKindRoad is a way traffic or people travel on; its Class is the
	// road class (motorway, primary, residential, path, ...).
	FeatureKindRoad FeatureKind = "road"

	// FeatureKindWater is a river, stream or body of water; its Class says
	// which.
	FeatureKindWater FeatureKind = "water"

	// FeatureKindPlace is a named place; its Class is the kind of place
	// (city, town, village, ...) and its Name is what the label shows.
	FeatureKindPlace FeatureKind = "place"
)

// VectorFeature is one map feature to draw: a polyline of Points (a single
// point for a place), closed back on itself when Closed.
type VectorFeature struct {
	Kind   FeatureKind
	Class  string
	Name   string
	Points []Coordinate
	Closed bool
}

// RasterToolInfo says which external raster tool a build uses.
type RasterToolInfo struct {
	Name    string
	Version string
}

// String is the tool as progress and summaries show it: GDAL 3.11.3.
func (i RasterToolInfo) String() string {
	if i.Version == "" {
		return i.Name
	}
	return i.Name + " " + i.Version
}

// ComposeRequest asks for a base map: the features drawn over the base image
// at BaseImagePath (satellite imagery or a hillshade, already warped onto
// the canvas of Area), in the given style, written to Destination under
// Name, carrying Attribution as its credit line.
type ComposeRequest struct {
	BaseImagePath string
	Area          BoundingBox
	Style         BuildStyle
	Labels        LabelMode

	// Imagery is the source of the base image: a CBERS-4A canvas is
	// colour-corrected before the features are drawn over it, because the
	// raw product is washed out; any other source is drawn as it is.
	Imagery     ImagerySource
	Features    []VectorFeature
	Destination string
	Name        string
	Attribution string
}

// BuildStage is one step of a build, in the words progress shows.
type BuildStage string

const (
	BuildStageChecking                BuildStage = "checking"
	BuildStageSearchingForScene       BuildStage = "searching for a scene"
	BuildStageGettingMapFeatures      BuildStage = "getting the map features"
	BuildStageFindingMapRegion        BuildStage = "finding the OpenStreetMap region"
	BuildStageDownloadingMapExtract   BuildStage = "downloading the OpenStreetMap extract"
	BuildStageReadingMapExtract       BuildStage = "reading the OpenStreetMap extract"
	BuildStageWarpingSatelliteImagery BuildStage = "warping satellite imagery"
	BuildStageComposingBaseMap        BuildStage = "composing the base map"
	BuildStageCroppingElevation       BuildStage = "cropping the elevation"
	BuildStageRegistering             BuildStage = "registering"
	BuildStagePlanningArea            BuildStage = "planning the area"
)

// GeoDataBuildProgress says which step of a build is starting, with a detail
// worth showing next to it (the tool found, the scene chosen, the name being
// registered) when there is one, and — for a step that moves a known
// amount of bytes, a download or the reading of a large file — how far it
// got, reported again and again as it goes.
type GeoDataBuildProgress struct {
	Stage  BuildStage
	Detail string

	Transfer    TransferProgress
	HasTransfer bool
}

// TransferProgress is how far a transfer of bytes got: how many are done,
// how many there are in all (0 when unknown) and how long it has taken so
// far. A download resumed from an earlier, interrupted one starts with
// Resumed bytes already done, which did not take any of Elapsed.
type TransferProgress struct {
	Done    int64
	Total   int64
	Elapsed time.Duration
	Resumed int64
}

// Fraction is the share of the transfer that is done, between 0 and 1, and
// false when the total is unknown.
func (t TransferProgress) Fraction() (float64, bool) {
	if t.Total <= 0 {
		return 0, false
	}
	return clamp(float64(t.Done)/float64(t.Total), 0, 1), true
}

// BytesPerSecond is the average speed of the transfer so far, 0 before any
// time has passed. Bytes resumed from an earlier download do not count.
func (t TransferProgress) BytesPerSecond() float64 {
	moved := t.Done - t.Resumed
	if t.Elapsed <= 0 || moved <= 0 {
		return 0
	}
	return float64(moved) / t.Elapsed.Seconds()
}

// Remaining is how long the rest of the transfer should take at the
// average speed so far, and false when that cannot be told: the total is
// unknown, or nothing moved yet.
func (t TransferProgress) Remaining() (time.Duration, bool) {
	speed := t.BytesPerSecond()
	if t.Total <= 0 || speed <= 0 {
		return 0, false
	}
	left := t.Total - t.Done
	if left < 0 {
		left = 0
	}
	return time.Duration(float64(left) / speed * float64(time.Second)), true
}

// GeoDataBuildSummary says what a build made: the area, the style, the
// scenes the imagery came from (none for the map style), the registered
// sources — each only when the target asked for it and it finished, which
// on a partial failure is how the caller knows what stayed registered — and
// anything worth warning about in what was built.
type GeoDataBuildSummary struct {
	Area  BoundingBox
	Style BuildStyle

	// Imagery is the imagery source asked for, which the scenes of the
	// detail map may not match when CBERS-4A fell back to Sentinel-2.
	Imagery ImagerySource

	// DetailArea is the track grown by the margin: where the base map
	// under the request's name is built, at the detail of before, and
	// where the map features are drawn. Area holds it and everything the
	// default flight sees.
	DetailArea BoundingBox

	Scenes []SatelliteScene

	BaseMap    GeoDataSource
	HasBaseMap bool

	// The surroundings map, built when Area reaches beyond DetailArea, and
	// the scenes its imagery came from.
	SurroundingsScenes []SatelliteScene
	Surroundings       GeoDataSource
	HasSurroundings    bool

	Elevation    GeoDataSource
	HasElevation bool

	Warnings []string
}

// mosaicDateSpreadWarning is how far apart the earliest and the latest
// scene of a mosaic may be before a warning says that seams between
// seasons may show.
const mosaicDateSpreadWarning = 90 * 24 * time.Hour

// Registered is the names of what the build registered, in the order it
// did: on a failure part way through, what stays registered.
func (s GeoDataBuildSummary) Registered() []string {
	var names []string
	if s.HasElevation {
		names = append(names, fmt.Sprintf("%q", s.Elevation.Name))
	}
	if s.HasBaseMap {
		names = append(names, fmt.Sprintf("%q", s.BaseMap.Name))
	}
	if s.HasSurroundings {
		names = append(names, fmt.Sprintf("%q", s.Surroundings.Name))
	}
	return names
}

// BuildWarnings is what is worth warning about in a finished build: a scene
// cloudier than a tenth of its area (several of them in one warning), a
// mosaic whose scenes are months apart, so seams between seasons may show,
// and map features so sparse the area is probably barely mapped. The
// satellite style draws no features, so it is never warned about them.
func BuildWarnings(style BuildStyle, scenes []SatelliteScene, features []VectorFeature) []string {
	warnings := SceneWarnings(scenes)
	if style != BuildStyleSatellite {
		roads := 0
		for _, feature := range features {
			if feature.Kind == FeatureKindRoad {
				roads++
			}
		}
		if roads < 20 {
			warnings = append(warnings, fmt.Sprintf("only %d roads found in the area; OpenStreetMap coverage there may be sparse", roads))
		}
	}
	return warnings
}

// SceneWarnings is what BuildWarnings says about the scenes alone.
func SceneWarnings(scenes []SatelliteScene) []string {
	var warnings []string
	var cloudy []SatelliteScene
	for _, scene := range scenes {
		if scene.CloudCoverPercent > 10 {
			cloudy = append(cloudy, scene)
		}
	}
	switch len(cloudy) {
	case 0:
	case 1:
		warnings = append(warnings, fmt.Sprintf("scene %s has %.1f%% cloud cover", cloudy[0].ID, cloudy[0].CloudCoverPercent))
	default:
		cloudiest := 0.0
		for _, scene := range cloudy {
			cloudiest = max(cloudiest, scene.CloudCoverPercent)
		}
		warnings = append(warnings, fmt.Sprintf("%d of the %d scenes have more than 10%% cloud cover, up to %.1f%%", len(cloudy), len(scenes), cloudiest))
	}
	if len(scenes) > 1 {
		first, last := sceneDates(scenes)
		if last.Sub(first) > mosaicDateSpreadWarning {
			warnings = append(warnings, fmt.Sprintf("the mosaic mixes scenes from %s to %s; seams between seasons may show",
				first.Format("2006-01-02"), last.Format("2006-01-02")))
		}
	}
	return warnings
}

// cbersArchiveCoverage is the extent the INPE CBERS-4A fused archive
// declares for itself: South America. It is only used to not ask the
// catalog where it cannot answer — a detail area outside it falls back to
// Sentinel-2 with the reason named — never to embed data of a region or to
// change behaviour anywhere else (021-cbers-imagery, research item 8).
var cbersArchiveCoverage = BoundingBox{
	MinLatitude:  -34.6,
	MaxLatitude:  6.0,
	MinLongitude: -74.9,
	MaxLongitude: -34.0,
}

// CBERSArchiveCovers reports whether area reaches into the coverage the
// CBERS-4A archive declares. A partially covered area is asked about
// anyway: the scenes themselves decide, and one that does not cover the
// detail area falls back like any other unusable scene.
func CBERSArchiveCovers(area BoundingBox) bool {
	return area.MinLatitude <= cbersArchiveCoverage.MaxLatitude &&
		area.MaxLatitude >= cbersArchiveCoverage.MinLatitude &&
		area.MinLongitude <= cbersArchiveCoverage.MaxLongitude &&
		area.MaxLongitude >= cbersArchiveCoverage.MinLongitude
}

// ImageryFallbackReason is why a build that asked for CBERS-4A built its
// detail map from Sentinel-2 instead, in the words the warning uses.
type ImageryFallbackReason string

const (
	// ImageryFallbackOutsideCoverage is a detail area outside the South
	// America coverage the CBERS-4A archive declares.
	ImageryFallbackOutsideCoverage ImageryFallbackReason = "the detail area is outside the South America coverage of the CBERS-4A archive"

	// ImageryFallbackNoScene is an archive with no scene covering the
	// detail area within the cloud limit: the published fused archive is
	// sparse, so this is a normal outcome, not an error.
	ImageryFallbackNoScene ImageryFallbackReason = "no CBERS-4A scene covers the detail area within the cloud limit (the published archive is sparse)"

	// ImageryFallbackCatalogUnavailable is the INPE catalog not answering,
	// or answering something that cannot be read.
	ImageryFallbackCatalogUnavailable ImageryFallbackReason = "the INPE catalog could not be reached or read"
)

// ImageryFallbackWarning is what the summary says when CBERS-4A was asked
// for and the detail map was built from Sentinel-2 instead: the fallback is
// declared, with its reason, never silent.
func ImageryFallbackWarning(reason ImageryFallbackReason) string {
	return fmt.Sprintf("no usable CBERS-4A scene for the detail area (%s); the detail map uses Sentinel-2 imagery instead", reason)
}

// cbersSceneAgeWarning is how old a CBERS-4A scene may be before a warning
// names its age: the archive is sparse, so an old clean scene may be the
// only one, and the user should know the imagery predates the track.
const cbersSceneAgeWarning = 365 * 24 * time.Hour

// ImageryWarnings is what is worth warning about in the imagery of a
// finished build, beyond SceneWarnings: a CBERS-4A detail scene older than
// a year, and a detail map and surroundings map from different imagery
// sources, whose colors may differ where they meet. now is when the build
// ran, for the age of the scene.
func ImageryWarnings(detail, surroundings []SatelliteScene, now time.Time) []string {
	var warnings []string
	if scenesImagery(detail) == ImageryCBERS {
		for _, scene := range detail {
			if now.Sub(scene.Date) > cbersSceneAgeWarning {
				warnings = append(warnings, fmt.Sprintf(
					"the CBERS-4A scene %s is from %s, over a year old; the published archive is sparse, and it was the usable scene for the detail area",
					scene.ID, scene.Date.Format("2006-01-02")))
			}
		}
	}
	if len(detail) > 0 && len(surroundings) > 0 && scenesImagery(detail) != scenesImagery(surroundings) {
		detailFirst, _ := sceneDates(detail)
		surroundingsFirst, _ := sceneDates(surroundings)
		warnings = append(warnings, fmt.Sprintf(
			"the detail map uses %s imagery (%s) and the surroundings %s imagery (%s); colors may differ where they meet",
			imageryName(detail), detailFirst.Format("2006-01-02"),
			imageryName(surroundings), surroundingsFirst.Format("2006-01-02")))
	}
	return warnings
}

// Expanded is b grown by marginMeters on every side: the area a build makes
// data for, around a track. A box crossing the antimeridian, an expansion
// that would cross it or reach a pole, and a margin that is not a finite
// number of meters of zero or more are refused with ErrInvalidBuildRequest:
// the build works on one plain rectangle of the map, and says so instead of
// producing a wrong one.
func (b BoundingBox) Expanded(marginMeters float64) (BoundingBox, error) {
	if math.IsNaN(marginMeters) || math.IsInf(marginMeters, 0) || marginMeters < 0 {
		return BoundingBox{}, fmt.Errorf("%w: the margin %v m is not valid, it must be zero or more", ErrInvalidBuildRequest, marginMeters)
	}
	if b.CrossesAntimeridian {
		return BoundingBox{}, fmt.Errorf("%w: the track crosses the antimeridian, which geodata build does not support", ErrInvalidBuildRequest)
	}

	latitudeMargin := marginMeters / MetersPerDegree
	expanded := BoundingBox{
		MinLatitude:  b.MinLatitude - latitudeMargin,
		MaxLatitude:  b.MaxLatitude + latitudeMargin,
		MinLongitude: b.MinLongitude,
		MaxLongitude: b.MaxLongitude,
	}
	if expanded.MinLatitude < -90 || expanded.MaxLatitude > 90 {
		return BoundingBox{}, fmt.Errorf("%w: the area expanded by %v m would reach a pole, which geodata build does not support", ErrInvalidBuildRequest, marginMeters)
	}

	// A degree of longitude is shorter away from the equator; the middle
	// latitude of the box is where the margin is measured.
	middleLatitude := (b.MinLatitude + b.MaxLatitude) / 2
	longitudeMargin := marginMeters / (MetersPerDegree * math.Cos(middleLatitude*math.Pi/180))
	expanded.MinLongitude -= longitudeMargin
	expanded.MaxLongitude += longitudeMargin
	if expanded.MinLongitude < -180 || expanded.MaxLongitude > 180 {
		return BoundingBox{}, fmt.Errorf("%w: the area expanded by %v m would cross the antimeridian, which geodata build does not support", ErrInvalidBuildRequest, marginMeters)
	}

	return expanded, nil
}
