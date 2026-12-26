package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen -destination mockapplication/geo_data_service.go -package mockapplication . GeoDataService

// GeoDataService manages the local repository of geo data sources — base
// maps and elevation files the user has already downloaded — and checks
// whether a GPS track is covered by them (FR-001 through FR-018). It
// depends only on ports declared in the domain, so it can be reused
// unchanged by any future entrypoint without duplicating any business rule
// (Constitution Principle III).
//
// A single service groups every operation on this one resource (register,
// list, remove, check coverage) — not one interface per use case — the
// same way GroupService groups Create/GetByID/AddUser/... in
// waliqueiroz/mystery-gifter-api. Its methods only orchestrate ports and
// domain entities/functions — the business rules themselves (what a
// GeoDataSource looks like, how coverage is computed) live in
// internal/domain (geo_data_source.go, geo_data_coverage.go), the same way
// GroupService.AddUser delegates the actual rule to domain.Group.AddUser.
type GeoDataService interface {
	// Register registers a local map or elevation data file under name,
	// discovering its type, format and geographic area from its content
	// (FR-001 through FR-008).
	Register(name, path string) (domain.GeoDataSource, error)

	// List returns every registered source, each with its live file
	// availability (FR-009, FR-010).
	List() ([]domain.GeoDataSummary, error)

	// Remove deletes the registered source with the given name (FR-011,
	// FR-012). Without deleteFile, the underlying data file is never
	// touched. With it, the file is deleted too, but only when it is the
	// tool's to delete — inside the data directory "geodata build" writes
	// to, and not also pointed to by another registered source
	// (GeoDataSource.FileDeletion); otherwise the removal says why it was
	// kept (019-osm-extract-and-cleanup).
	Remove(name string, deleteFile bool) (domain.SourceRemoval, error)

	// Clear removes every registered source at once (010-geo-data-source-control
	// FR-001, FR-002), and with deleteFiles also the files that are the
	// tool's to delete, the same way Remove does (019-osm-extract-and-cleanup).
	// Without confirmed, nothing is removed: it reports, via
	// ErrRegistryClearNotConfirmed, how many entries would be removed (FR-003).
	Clear(confirmed, deleteFiles bool) ([]domain.SourceRemoval, error)

	// CheckCoverage verifies whether the track read from reader is covered
	// by the registered sources (FR-013 through FR-018), or, when selection
	// names one, exclusively by the requested source of that type
	// (010-geo-data-source-control FR-004 through FR-010).
	CheckCoverage(reader io.Reader, selection domain.SourceSelection) (domain.CoverageReport, error)

	// ElevationAt reads the elevation of a coordinate from the registered
	// elevation data (FR-017, FR-018): the cell that contains it, in the
	// source that wins there. A cell the file has no value for is a reading
	// without value, not an error; a coordinate no source covers fails with
	// ErrElevationNotCovered.
	ElevationAt(latitude, longitude float64) (domain.ElevationReading, error)

	// Build makes the base map and/or elevation covering the track read from
	// reader — the track grown by the margin, and everything a flight with
	// the default settings of "fly" sees — from open data, and registers
	// what it made — the one operation
	// that downloads anything, and only because the user explicitly asked
	// for it. The external raster tool is probed before anything is
	// downloaded; the elevation is built and registered first, so when the
	// base map then fails, the elevation stays registered and the error
	// says so (the summary returned with the error says it too). progress
	// is called as each stage starts (it may be nil). Interrupting ctx
	// fails with ErrGeoDataBuildInterrupted.
	Build(ctx context.Context, reader io.Reader, request domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error)
}

type geoDataService struct {
	repository   domain.GeoDataRepository
	inspector    domain.GeoDataInspector
	fileChecker  domain.FileChecker
	trackService TrackService

	elevationReader domain.ElevationReader

	// build is what Build needs beyond the registry: see
	// GeoDataBuildDependencies
	build GeoDataBuildDependencies
}

// GeoDataBuildDependencies is what GeoDataService.Build needs beyond the
// registry: where scenes and map features come from, the external raster
// tool, the base map composer, a temporary workspace for intermediate
// images, the directory built files are written to, and — to cover what a
// flight with the default settings of "fly" sees — the camera planner, the
// default plan parameters of "fly" and the slice tuning that turns a plan
// into the area it needs. A GeoDataService that never builds can be given
// the zero value.
type GeoDataBuildDependencies struct {
	SceneCatalog domain.SceneCatalog

	// CbersSceneCatalog finds CBERS-4A scenes for a build that asks for
	// --imagery cbers. It may be nil — a build that never asks never needs
	// it — and a build that asks without it falls back to Sentinel-2,
	// declared, the same way an unreachable catalog does.
	CbersSceneCatalog domain.SceneCatalog
	VectorSource      domain.VectorSource
	RasterProcessor   domain.RasterProcessor
	BaseMapComposer   domain.BaseMapComposer
	Workspace         domain.Workspace
	DataDirectory     string

	// FileRemover deletes the files the build wrote, inside DataDirectory,
	// when "geodata remove" or "geodata clear" is asked to delete them too.
	FileRemover domain.FileRemover

	CameraPlanService CameraPlanService
	DefaultPlan       domain.PlanParameters
	SliceTuning       domain.SliceTuning
}

// NewGeoDataService creates a GeoDataService backed by the given ports and
// by the TrackService that provides the cleaned track for coverage checks.
// The ElevationReader reads the elevation of a coordinate, and build holds
// what Build needs.
func NewGeoDataService(
	repository domain.GeoDataRepository,
	inspector domain.GeoDataInspector,
	fileChecker domain.FileChecker,
	trackService TrackService,
	elevationReader domain.ElevationReader,
	build GeoDataBuildDependencies,
) GeoDataService {
	return &geoDataService{
		repository:   repository,
		inspector:    inspector,
		fileChecker:  fileChecker,
		trackService: trackService,

		elevationReader: elevationReader,

		build: build,
	}
}

func (s *geoDataService) Register(name, path string) (domain.GeoDataSource, error) {
	return s.register(name, path, "", false)
}

// register is the one flow every registration goes through, by hand or from
// a build: refuse a name already used (unless replace, when the entry of
// that name is replaced), discover type, format and area from the file, and
// save the source with its origin.
func (s *geoDataService) register(name, path, origin string, replace bool) (domain.GeoDataSource, error) {
	if !replace {
		_, found, err := s.repository.FindByName(name)
		if err != nil {
			return domain.GeoDataSource{}, err
		}
		if found {
			return domain.GeoDataSource{}, domain.ErrDataSourceNameAlreadyUsed
		}
	}

	inspected, err := s.inspector.Inspect(path)
	if err != nil {
		return domain.GeoDataSource{}, err
	}

	source := domain.NewGeoDataSourceWithOrigin(name, path, inspected, origin)

	if err := s.repository.Save(source); err != nil {
		return domain.GeoDataSource{}, err
	}

	return source, nil
}

func (s *geoDataService) List() ([]domain.GeoDataSummary, error) {
	sources, err := s.repository.List()
	if err != nil {
		return nil, err
	}

	summaries := make([]domain.GeoDataSummary, len(sources))
	for i, source := range sources {
		summaries[i] = domain.GeoDataSummary{
			Source:    source,
			Available: s.fileChecker.Exists(source.Path),
		}
	}

	return summaries, nil
}

func (s *geoDataService) Remove(name string, deleteFile bool) (domain.SourceRemoval, error) {
	source, found, err := s.repository.FindByName(name)
	if err != nil {
		return domain.SourceRemoval{}, err
	}
	if !found {
		return domain.SourceRemoval{}, domain.ErrDataSourceNotRegistered
	}

	var remaining []domain.GeoDataSource
	if deleteFile {
		remaining, err = s.repository.List()
		if err != nil {
			return domain.SourceRemoval{}, err
		}
	}

	if err := s.repository.Delete(name); err != nil {
		return domain.SourceRemoval{}, err
	}
	removal := domain.SourceRemoval{Source: source}
	if !deleteFile {
		return removal, nil
	}
	return s.deleteFile(removal, remaining)
}

func (s *geoDataService) Clear(confirmed, deleteFiles bool) ([]domain.SourceRemoval, error) {
	sources, err := s.repository.List()
	if err != nil {
		return nil, err
	}

	if !confirmed {
		return nil, fmt.Errorf("%w: %d entries would be removed; re-run with --confirm", domain.ErrRegistryClearNotConfirmed, len(sources))
	}

	if err := s.repository.Clear(); err != nil {
		return nil, err
	}
	removals := make([]domain.SourceRemoval, len(sources))
	for i, source := range sources {
		removals[i] = domain.SourceRemoval{Source: source}
	}
	if !deleteFiles {
		return removals, nil
	}
	// Every entry is gone at once, so no remaining entry keeps a file: a
	// file two entries shared is deleted once, by the first of them, and
	// is already missing for the second.
	for i := range removals {
		removals[i], err = s.deleteFile(removals[i], nil)
		if err != nil {
			return removals, err
		}
	}
	return removals, nil
}

// deleteFile deletes the file of a source already removed from the
// registry, when it is the tool's to delete; remaining is the registry as
// it was before the removal, which the rule consults for another source
// pointing to the same file.
func (s *geoDataService) deleteFile(removal domain.SourceRemoval, remaining []domain.GeoDataSource) (domain.SourceRemoval, error) {
	deletable, kept := removal.Source.FileDeletion(s.build.DataDirectory, remaining)
	if !deletable {
		removal.FileKept = kept
		return removal, nil
	}
	if !s.fileChecker.Exists(removal.Source.Path) {
		removal.FileKept = domain.FileKeptMissing
		return removal, nil
	}
	if err := s.build.FileRemover.Remove(removal.Source.Path); err != nil {
		return removal, fmt.Errorf("removed %q from the registry, but could not delete its file %s: %w", removal.Source.Name, removal.Source.Path, err)
	}
	removal.FileDeleted = true
	return removal, nil
}

func (s *geoDataService) CheckCoverage(reader io.Reader, selection domain.SourceSelection) (domain.CoverageReport, error) {
	// The selection is resolved first, before treating the track, so an
	// invalid requested name is refused before any other work
	// (010-geo-data-source-control FR-006).
	sources, err := s.repository.List()
	if err != nil {
		return domain.CoverageReport{}, err
	}
	baseMaps, elevations := partitionAvailableSources(s.fileChecker, sources)
	baseMaps, elevations, err = selection.Resolve(baseMaps, elevations)
	if err != nil {
		return domain.CoverageReport{}, err
	}

	// The route used for coverage is cleaned but not simplified/smoothed:
	// those two steps are rendering preparation and could shift points,
	// masking a real coverage gap (research.md item 9).
	cleaned, err := s.trackService.Clean(reader)
	if err != nil {
		return domain.CoverageReport{}, err
	}

	return cleaned.Route.Coverage(baseMaps, elevations), nil
}

func (s *geoDataService) ElevationAt(latitude, longitude float64) (domain.ElevationReading, error) {
	coordinate, err := domain.NewCoordinate(latitude, longitude)
	if err != nil {
		return domain.ElevationReading{}, err
	}

	sources, err := s.repository.List()
	if err != nil {
		return domain.ElevationReading{}, err
	}
	_, elevations := partitionAvailableSources(s.fileChecker, sources)

	source, found := domain.SelectSource(elevations, coordinate.Latitude, coordinate.Longitude)
	if !found {
		return domain.ElevationReading{}, fmt.Errorf("%w: latitude %g, longitude %g (\"geodata list\" shows what is registered)", domain.ErrElevationNotCovered, coordinate.Latitude, coordinate.Longitude)
	}

	info, err := s.elevationReader.Describe(source.Path)
	if err != nil {
		return domain.ElevationReading{}, sourceError(source, err)
	}

	// the same cell a slice reads for the point (info.CellAt), so the value
	// of a query and the one in a slice always agree (FR-018)
	row, col := info.CellAt(coordinate.Latitude, coordinate.Longitude)
	read, err := s.elevationReader.ReadWindow(source.Path, domain.GridWindow{FirstRow: row, FirstCol: col, Rows: 1, Cols: 1})
	if err != nil {
		return domain.ElevationReading{}, sourceError(source, err)
	}
	if len(read.Values) != 1 {
		return domain.ElevationReading{}, sourceError(source, fmt.Errorf("%w: the reader gave %d samples for one cell", domain.ErrGeoDataContentUnreadable, len(read.Values)))
	}

	return domain.NewElevationReading(coordinate, source, row, col, read.Values[0]), nil
}

// partitionAvailableSources splits sources into base map and elevation
// candidates, excluding any whose file is no longer found (FR-017) — needs a
// FileChecker, so it stays here rather than in domain.Route.Coverage, which is
// a pure function.
func partitionAvailableSources(fileChecker domain.FileChecker, sources []domain.GeoDataSource) (baseMaps, elevations []domain.GeoDataSource) {
	for _, source := range sources {
		if !fileChecker.Exists(source.Path) {
			continue
		}
		switch source.Type {
		case domain.DataTypeBaseMap:
			baseMaps = append(baseMaps, source)
		case domain.DataTypeElevation:
			elevations = append(elevations, source)
		}
	}
	return baseMaps, elevations
}

// maxBuildTrackBytes bounds how much of a track file Build reads into
// memory: far more than any GPS track, so only a file that is not one is
// refused.
const maxBuildTrackBytes = 256 << 20

func (s *geoDataService) Build(ctx context.Context, reader io.Reader, request domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error) {
	b := s.build
	summary := domain.GeoDataBuildSummary{Style: request.Style, Imagery: request.Imagery}
	if progress == nil {
		progress = func(domain.GeoDataBuildProgress) {}
	}
	report := func(stage domain.BuildStage, detail string) {
		progress(domain.GeoDataBuildProgress{Stage: stage, Detail: detail})
	}
	// fail is every way out with an error: an interruption is named as one,
	// and a build that already registered some of its files says which stay
	// registered, since each file is registered as it finishes.
	fail := func(err error) (domain.GeoDataBuildSummary, error) {
		err = buildInterruption(ctx, err)
		if stays := summary.Registered(); len(stays) > 0 {
			err = fmt.Errorf("%w (already built and still registered: %s)", err, strings.Join(stays, ", "))
		}
		return summary, err
	}

	// The external tool is probed before anything else — before the track
	// is even read — so a build that cannot run refuses early, without
	// downloading anything.
	report(domain.BuildStageChecking, "")
	tool, err := b.RasterProcessor.Probe(ctx)
	if err != nil {
		return fail(err)
	}
	report(domain.BuildStageChecking, tool.String())

	// The track is read twice — once cleaned, once planned — so it is read
	// into memory once, up to a bound no GPS track comes near.
	track, err := io.ReadAll(io.LimitReader(reader, maxBuildTrackBytes+1))
	if err != nil {
		return fail(err)
	}
	if len(track) > maxBuildTrackBytes {
		return fail(fmt.Errorf("%w: the track file is larger than %d MiB, which is not a GPS track", domain.ErrInvalidBuildRequest, maxBuildTrackBytes>>20))
	}

	// The detail area is the cleaned track's bounding box, grown by the
	// margin: cleaned, not simplified, for the same reason coverage checks
	// use the cleaned route — the data must cover where the track really
	// goes. The base map under the request's name is built for it alone,
	// at the detail of a canvas that size, and the map features are drawn
	// on it.
	cleaned, err := s.trackService.Clean(bytes.NewReader(track))
	if err != nil {
		return fail(err)
	}
	detail, err := cleaned.Route.BoundingBox().Expanded(request.MarginMeters)
	if err != nil {
		return fail(err)
	}

	// The whole area is the detail area together with everything a flight
	// with the default settings of "fly" sees — the opening and closing
	// frames show the whole track from afar — so that flight needs no
	// second build. The elevation covers all of it, and a coarser
	// surroundings map covers what lies beyond the detail area, so the
	// detail near the track is never traded for the size of the area.
	plan, err := b.CameraPlanService.Generate(bytes.NewReader(track), b.DefaultPlan, nil)
	if err != nil {
		return fail(err)
	}
	area, err := domain.BuildArea(detail, plan.AreaOfInterest(b.SliceTuning))
	if err != nil {
		return fail(err)
	}
	if err := request.EnsureAreaWithinLimit(area); err != nil {
		return fail(err)
	}
	summary.Area, summary.DetailArea = area, detail
	width, height := area.Extent()
	report(domain.BuildStagePlanningArea, fmt.Sprintf("about %.0f km² (%.0f by %.0f km)", width*height, width, height))
	surroundings := request.Target.IncludesBaseMap() && area != detail

	registered, err := s.repository.List()
	if err != nil {
		return fail(err)
	}
	baseMaps, elevations := partitionAvailableSources(s.fileChecker, registered)
	if err := request.EnsureNoConflicts(area, registered, append(baseMaps, elevations...)); err != nil {
		return fail(err)
	}
	if surroundings {
		if err := request.EnsureSurroundingsNameFree(registered); err != nil {
			return fail(err)
		}
	}

	// A destination file already on disk — left behind by an earlier build
	// whose registry entry was removed, say — is refused too, before
	// anything is downloaded: without --force, no file is overwritten in
	// silence.
	elevationPath := filepath.Join(b.DataDirectory, request.ElevationName()+".tif")
	baseMapPath := filepath.Join(b.DataDirectory, request.BaseMapName()+".mbtiles")
	surroundingsPath := filepath.Join(b.DataDirectory, request.SurroundingsName()+".mbtiles")
	var existing []string
	if request.Target.IncludesElevation() && s.fileChecker.Exists(elevationPath) {
		existing = append(existing, elevationPath)
	}
	if request.Target.IncludesBaseMap() && s.fileChecker.Exists(baseMapPath) {
		existing = append(existing, baseMapPath)
	}
	if surroundings && s.fileChecker.Exists(surroundingsPath) {
		existing = append(existing, surroundingsPath)
	}
	if err := request.EnsureDestinationsFree(existing); err != nil {
		return fail(err)
	}

	if err := b.Workspace.EnsureDirectory(b.DataDirectory); err != nil {
		return fail(err)
	}

	// The elevation first: it is the quick half, and the map style shades
	// its relief from it.
	if request.Target.IncludesElevation() {
		report(domain.BuildStageCroppingElevation, "")
		if err := b.RasterProcessor.CropElevation(ctx, area, elevationPath); err != nil {
			return fail(err)
		}
		report(domain.BuildStageRegistering, request.ElevationName())
		elevation, err := s.register(request.ElevationName(), elevationPath, request.ElevationOrigin(), request.Force)
		if err != nil {
			return fail(err)
		}
		summary.Elevation, summary.HasElevation = elevation, true
	}

	if !request.Target.IncludesBaseMap() {
		return summary, nil
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}

	// One temporary directory holds the intermediate images of both base
	// maps, made only when the first of them is needed.
	var temporary string
	var removeTemporary func() error
	defer func() {
		if removeTemporary != nil {
			_ = removeTemporary()
		}
	}()
	temporaryFile := func(name string) (string, error) {
		if temporary == "" {
			directory, remove, err := b.Workspace.NewTemporary()
			if err != nil {
				return "", err
			}
			temporary, removeTemporary = directory, remove
		}
		return filepath.Join(temporary, name), nil
	}

	// The map style shades the relief of the elevation: the one this build
	// made, or a temporary one of the whole area, cropped once.
	shadedElevation := ""
	if summary.HasElevation {
		shadedElevation = elevationPath
	}
	elevationToShade := func() (string, error) {
		if shadedElevation != "" {
			return shadedElevation, nil
		}
		path, err := temporaryFile("elevation.tif")
		if err != nil {
			return "", err
		}
		report(domain.BuildStageCroppingElevation, "")
		if err := b.RasterProcessor.CropElevation(ctx, area, path); err != nil {
			return "", err
		}
		shadedElevation = path
		return path, nil
	}

	// The base map of the detail area, exactly as a build of that area
	// alone makes it: its own scenes, its own canvas, and the map features.
	detailMap, err := s.buildBaseMap(ctx, progress, request, baseMapPart{
		imagery:          request.Imagery,
		allowFallback:    true,
		area:             detail,
		name:             request.BaseMapName(),
		path:             baseMapPath,
		labels:           request.Labels,
		withFeatures:     request.Style != domain.BuildStyleSatellite,
		baseImage:        "base.png",
		temporaryFile:    temporaryFile,
		elevationToShade: elevationToShade,
		attribution:      request.BaseMapAttribution,
	})
	summary.Scenes = detailMap.scenes
	if err != nil {
		return fail(err)
	}
	baseMap, err := s.register(request.BaseMapName(), baseMapPath, request.BaseMapOrigin(detailMap.scenes), request.Force)
	if err != nil {
		return fail(err)
	}
	summary.BaseMap, summary.HasBaseMap = baseMap, true
	summary.Warnings = append(detailMap.warnings, domain.BuildWarnings(request.Style, detailMap.scenes, detailMap.features)...)

	// The surroundings map of the whole area, for what the opening and the
	// closing frames see beyond the detail area. Only the imagery or the
	// relief: from that far, map features would not show, and asking the
	// map service for every road of so large an area is more than it
	// answers. Inside the detail area the detail map wins, being smaller.
	if !surroundings {
		summary.Warnings = append(summary.Warnings, domain.ImageryWarnings(detailMap.scenes, nil, time.Now())...)
		return summary, nil
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	surroundingsMap, err := s.buildBaseMap(ctx, progress, request, baseMapPart{
		// The surroundings always use Sentinel-2: its archive covers the
		// whole area a flight sees, where the sparse CBERS-4A archive
		// rarely has a scene that wide, and the detail near the track is
		// where the sharper imagery shows (stage 21).
		imagery:          domain.ImagerySentinel,
		area:             area,
		name:             request.SurroundingsName(),
		path:             surroundingsPath,
		labels:           domain.LabelModeNone,
		baseImage:        "surroundings.png",
		temporaryFile:    temporaryFile,
		elevationToShade: elevationToShade,
		attribution:      request.SurroundingsAttribution,
	})
	summary.SurroundingsScenes = surroundingsMap.scenes
	if err != nil {
		return fail(err)
	}
	registeredSurroundings, err := s.register(request.SurroundingsName(), surroundingsPath, request.SurroundingsOrigin(surroundingsMap.scenes), request.Force)
	if err != nil {
		return fail(err)
	}
	summary.Surroundings, summary.HasSurroundings = registeredSurroundings, true
	for _, warning := range domain.SceneWarnings(surroundingsMap.scenes) {
		summary.Warnings = append(summary.Warnings, "surroundings map: "+warning)
	}
	summary.Warnings = append(summary.Warnings,
		domain.ImageryWarnings(detailMap.scenes, surroundingsMap.scenes, time.Now())...)

	return summary, nil
}

// baseMapPart is one of the base maps a build makes: the detail map of the
// track with its margin, or the surroundings map of the whole area.
type baseMapPart struct {
	imagery domain.ImagerySource

	// allowFallback is whether this part may fall back to Sentinel-2,
	// declared, when the imagery it asked for has no usable scene: the
	// detail map may, the surroundings map never asks for anything else.
	allowFallback bool

	area         domain.BoundingBox
	name, path   string
	labels       domain.LabelMode
	withFeatures bool // the map features of area are downloaded and drawn

	baseImage        string // the name of its base image, in the temporary directory
	temporaryFile    func(name string) (string, error)
	elevationToShade func() (string, error) // for the map style
	attribution      func([]domain.SatelliteScene) string
}

// builtBaseMap is what buildBaseMap used: the scenes (none for the map
// style) and the map features.
type builtBaseMap struct {
	scenes   []domain.SatelliteScene
	features []domain.VectorFeature

	// warnings is what choosing the scenes already had to declare, such
	// as a fallback to Sentinel-2.
	warnings []string
}

// buildBaseMap makes the base image of part — satellite imagery of the
// scenes chosen for its area, or the shaded relief for the map style —
// draws the map features over it when part asks for them, and composes it
// into part.path. What it used is returned also when a later step fails.
func (s *geoDataService) buildBaseMap(ctx context.Context, progress func(domain.GeoDataBuildProgress), request domain.GeoDataBuildRequest, part baseMapPart) (builtBaseMap, error) {
	b := s.build
	report := func(stage domain.BuildStage, detail string) {
		progress(domain.GeoDataBuildProgress{Stage: stage, Detail: detail})
	}
	var built builtBaseMap

	if request.Style != domain.BuildStyleMap {
		report(domain.BuildStageSearchingForScene, part.name)
		scenes, warnings, err := s.findScenes(ctx, request, part)
		built.scenes, built.warnings = scenes, warnings
		if err != nil {
			return built, err
		}
	}

	if part.withFeatures {
		report(domain.BuildStageGettingMapFeatures, "")
		features, err := b.VectorSource.Features(ctx, part.area, progress)
		if err != nil {
			return built, err
		}
		built.features = features
	}

	baseImage, err := part.temporaryFile(part.baseImage)
	if err != nil {
		return built, err
	}
	switch request.Style {
	case domain.BuildStyleMap:
		elevation, err := part.elevationToShade()
		if err != nil {
			return built, err
		}
		report(domain.BuildStageComposingBaseMap, part.name)
		if err := b.RasterProcessor.Hillshade(ctx, elevation, part.area, baseImage); err != nil {
			return built, err
		}
	default:
		report(domain.BuildStageWarpingSatelliteImagery, domain.SceneListing(built.scenes))
		if err := b.RasterProcessor.WarpImagery(ctx, built.scenes, part.area, baseImage); err != nil {
			if part.allowFallback && len(built.scenes) > 0 &&
				built.scenes[0].Imagery == domain.ImageryCBERS &&
				!errors.Is(err, domain.ErrGeoDataBuildInterrupted) && ctx.Err() == nil {
				// The fallback covers the search, not reading the chosen
				// scene's window from the INPE server (021, review): the
				// build fails, but it says how the same area is built
				// from the other source.
				return built, fmt.Errorf(
					"%w; reading the CBERS-4A scene failed, and --imagery sentinel builds the same detail area from Sentinel-2", err)
			}
			return built, err
		}
		report(domain.BuildStageComposingBaseMap, part.name)
	}

	imagery := domain.ImagerySentinel
	if len(built.scenes) > 0 && built.scenes[0].Imagery != "" {
		imagery = built.scenes[0].Imagery
	}
	err = b.BaseMapComposer.Compose(ctx, domain.ComposeRequest{
		BaseImagePath: baseImage,
		Area:          part.area,
		Style:         request.Style,
		Imagery:       imagery,
		Labels:        part.labels,
		Features:      built.features,
		Destination:   part.path,
		Name:          part.name,
		Attribution:   part.attribution(built.scenes),
	})
	if err != nil {
		return built, err
	}
	report(domain.BuildStageRegistering, part.name)
	return built, nil
}

// findScenes is the scenes part is built from: the ones of the imagery it
// asked for, chosen by domain.SelectScenes. When the detail map asked for
// CBERS-4A and no usable scene covers it — the sparse archive has no
// scene within the cloud limit (which is also what an area outside the
// extent the archive declares gets: the catalog itself answers with no
// scene; no region box is embedded here), or the INPE catalog cannot be
// reached or read — the
// scenes are Sentinel-2 instead and the warning declares it, with the
// reason: the user asked for sharpness, and a finished build that says
// what it used is worth more than a failed one, as long as nothing is
// silent. An interruption never falls back, and neither does a Sentinel-2
// search that fails or finds nothing: that stays the error it is today.
func (s *geoDataService) findScenes(ctx context.Context, request domain.GeoDataBuildRequest, part baseMapPart) ([]domain.SatelliteScene, []string, error) {
	b := s.build

	if part.imagery == domain.ImageryCBERS && part.allowFallback {
		var reason domain.ImageryFallbackReason
		switch {
		case b.CbersSceneCatalog == nil:
			reason = domain.ImageryFallbackCatalogUnavailable
		default:
			found, err := b.CbersSceneCatalog.FindScenes(ctx, part.area, request.MaxCloudPercent)
			switch {
			case err == nil:
				if scenes := domain.SelectScenes(found, part.area); scenes != nil {
					return scenes, nil, nil
				}
				reason = domain.ImageryFallbackNoScene
			case errors.Is(err, domain.ErrGeoDataBuildInterrupted) || ctx.Err() != nil:
				return nil, nil, err
			case errors.Is(err, domain.ErrGeoDataDownloadFailed):
				reason = domain.ImageryFallbackCatalogUnavailable
			default:
				return nil, nil, err
			}
		}
		scenes, err := s.sentinelScenes(ctx, request, part)
		if err != nil {
			return nil, nil, err
		}
		return scenes, []string{domain.ImageryFallbackWarning(reason)}, nil
	}

	scenes, err := s.sentinelScenes(ctx, request, part)
	return scenes, nil, err
}

// sentinelScenes is the Sentinel-2 scenes covering part, or the error the
// search or the selection gives.
func (s *geoDataService) sentinelScenes(ctx context.Context, request domain.GeoDataBuildRequest, part baseMapPart) ([]domain.SatelliteScene, error) {
	found, err := s.build.SceneCatalog.FindScenes(ctx, part.area, request.MaxCloudPercent)
	if err != nil {
		return nil, err
	}
	scenes := domain.SelectScenes(found, part.area)
	if scenes == nil {
		return nil, fmt.Errorf("%w: no scene with at most %g%% cloud cover covers the area of %q; try a larger --max-cloud", domain.ErrNoSceneFound, request.MaxCloudPercent, part.name)
	}
	return scenes, nil
}

// buildInterruption names an error the context caused — or one an adapter
// already named — as the interruption it is; any other error is left as it
// is, the same way videoInterruption does for an assembly.
func buildInterruption(ctx context.Context, err error) error {
	if errors.Is(err, domain.ErrGeoDataBuildInterrupted) {
		return err
	}
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return domain.ErrGeoDataBuildInterrupted
	}
	return err
}
