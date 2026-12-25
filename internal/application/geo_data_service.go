package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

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

	// Remove deletes the registered source with the given name, without
	// touching the underlying data file on disk (FR-011, FR-012).
	Remove(name string) error

	// Clear removes every registered source at once (010-geo-data-source-control
	// FR-001, FR-002). Without confirmed, nothing is removed: it reports, via
	// ErrRegistryClearNotConfirmed, how many entries would be removed (FR-003).
	Clear(confirmed bool) (removedCount int, err error)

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

	// the build ports, and where built files are kept
	sceneCatalog    domain.SceneCatalog
	vectorSource    domain.VectorSource
	rasterProcessor domain.RasterProcessor
	baseMapComposer domain.BaseMapComposer
	workspace       domain.Workspace
	dataDirectory   string

	// what a build reads to cover the area "fly" sees with its defaults:
	// the camera planner, the default plan parameters of "fly" and the
	// slice tuning that turns a plan into the area it needs
	cameraPlanService CameraPlanService
	defaultPlan       domain.PlanParameters
	sliceTuning       domain.SliceTuning
}

// NewGeoDataService creates a GeoDataService backed by the given ports and
// by the TrackService that provides the cleaned track for coverage checks.
// The ElevationReader reads the elevation of a coordinate. The remaining
// ports and the data directory serve Build: where scenes and map features
// come from, the external raster tool, the base map composer, a temporary
// workspace for intermediate images, and the directory built files are
// written to. The camera plan service, with the default plan parameters of
// "fly" and the slice tuning, says what a flight with those defaults sees,
// so the build covers it too.
func NewGeoDataService(
	repository domain.GeoDataRepository,
	inspector domain.GeoDataInspector,
	fileChecker domain.FileChecker,
	trackService TrackService,
	elevationReader domain.ElevationReader,
	sceneCatalog domain.SceneCatalog,
	vectorSource domain.VectorSource,
	rasterProcessor domain.RasterProcessor,
	baseMapComposer domain.BaseMapComposer,
	workspace domain.Workspace,
	dataDirectory string,
	cameraPlanService CameraPlanService,
	defaultPlan domain.PlanParameters,
	sliceTuning domain.SliceTuning,
) GeoDataService {
	return &geoDataService{
		repository:   repository,
		inspector:    inspector,
		fileChecker:  fileChecker,
		trackService: trackService,

		elevationReader: elevationReader,

		sceneCatalog:    sceneCatalog,
		vectorSource:    vectorSource,
		rasterProcessor: rasterProcessor,
		baseMapComposer: baseMapComposer,
		workspace:       workspace,
		dataDirectory:   dataDirectory,

		cameraPlanService: cameraPlanService,
		defaultPlan:       defaultPlan,
		sliceTuning:       sliceTuning,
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

func (s *geoDataService) Remove(name string) error {
	_, found, err := s.repository.FindByName(name)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrDataSourceNotRegistered
	}

	return s.repository.Delete(name)
}

func (s *geoDataService) Clear(confirmed bool) (int, error) {
	sources, err := s.repository.List()
	if err != nil {
		return 0, err
	}

	if !confirmed {
		return len(sources), fmt.Errorf("%w: %d entries would be removed; re-run with --confirm", domain.ErrRegistryClearNotConfirmed, len(sources))
	}

	if err := s.repository.Clear(); err != nil {
		return 0, err
	}
	return len(sources), nil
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

func (s *geoDataService) Build(ctx context.Context, reader io.Reader, request domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error) {
	summary := domain.GeoDataBuildSummary{Style: request.Style}
	report := func(stage domain.BuildStage, detail string) {
		if progress != nil {
			progress(domain.GeoDataBuildProgress{Stage: stage, Detail: detail})
		}
	}
	// fail is every way out with an error: an interruption is named as one,
	// and a build that already registered its elevation says that the
	// elevation stays, since each file is registered as it finishes.
	fail := func(err error) (domain.GeoDataBuildSummary, error) {
		err = buildInterruption(ctx, err)
		if summary.HasElevation && !summary.HasBaseMap {
			err = fmt.Errorf("%w (the elevation %q was already built and stays registered)", err, summary.Elevation.Name)
		}
		return summary, err
	}

	// The external tool is probed before anything else — before the track
	// is even read — so a build that cannot run refuses early, without
	// downloading anything.
	report(domain.BuildStageChecking, "")
	tool, err := s.rasterProcessor.Probe(ctx)
	if err != nil {
		return fail(err)
	}
	report(domain.BuildStageChecking, tool.String())

	// The track is read twice — once cleaned, once planned — so it is read
	// into memory once.
	track, err := io.ReadAll(reader)
	if err != nil {
		return fail(err)
	}

	// The detail area is the cleaned track's bounding box, grown by the
	// margin: cleaned, not simplified, for the same reason coverage checks
	// use the cleaned route — the data must cover where the track really
	// goes. It is where the map features are drawn.
	cleaned, err := s.trackService.Clean(bytes.NewReader(track))
	if err != nil {
		return fail(err)
	}
	detail, err := cleaned.Route.BoundingBox().Expanded(request.MarginMeters)
	if err != nil {
		return fail(err)
	}

	// The area built is the detail area together with everything a flight
	// with the default settings of "fly" sees — the opening and closing
	// frames show the whole track from afar — so that flight needs no
	// second build.
	plan, err := s.cameraPlanService.Generate(bytes.NewReader(track), s.defaultPlan, nil)
	if err != nil {
		return fail(err)
	}
	area, err := domain.BuildArea(detail, plan.AreaOfInterest(s.sliceTuning))
	if err != nil {
		return fail(err)
	}
	if err := request.EnsureAreaWithinLimit(area); err != nil {
		return fail(err)
	}
	summary.Area = area

	registered, err := s.repository.List()
	if err != nil {
		return fail(err)
	}
	baseMaps, elevations := partitionAvailableSources(s.fileChecker, registered)
	if err := request.EnsureNoConflicts(area, registered, append(baseMaps, elevations...)); err != nil {
		return fail(err)
	}

	// A destination file already on disk — left behind by an earlier build
	// whose registry entry was removed, say — is refused too, before
	// anything is downloaded: without --force, no file is overwritten in
	// silence.
	elevationPath := filepath.Join(s.dataDirectory, request.ElevationName()+".tif")
	baseMapPath := filepath.Join(s.dataDirectory, request.BaseMapName()+".mbtiles")
	var existing []string
	if request.Target.IncludesElevation() && s.fileChecker.Exists(elevationPath) {
		existing = append(existing, elevationPath)
	}
	if request.Target.IncludesBaseMap() && s.fileChecker.Exists(baseMapPath) {
		existing = append(existing, baseMapPath)
	}
	if err := request.EnsureDestinationsFree(existing); err != nil {
		return fail(err)
	}

	if err := s.workspace.EnsureDirectory(s.dataDirectory); err != nil {
		return fail(err)
	}

	// The elevation first: it is the quick half, and the map style shades
	// its relief from it.
	if request.Target.IncludesElevation() {
		report(domain.BuildStageCroppingElevation, "")
		if err := s.rasterProcessor.CropElevation(ctx, area, elevationPath); err != nil {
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

	// The base image: satellite imagery, except in the map style, which
	// shades the relief instead — cropping a temporary elevation for the
	// shading when this build did not make one to keep.
	var scenes []domain.SatelliteScene
	if request.Style != domain.BuildStyleMap {
		report(domain.BuildStageSearchingForScene, "")
		found, err := s.sceneCatalog.FindScenes(ctx, area, request.MaxCloudPercent)
		if err != nil {
			return fail(err)
		}
		scenes = domain.SelectScenes(found, area)
		if scenes == nil {
			return fail(fmt.Errorf("%w: no scene with at most %g%% cloud cover covers the area; try a larger --max-cloud", domain.ErrNoSceneFound, request.MaxCloudPercent))
		}
		summary.Scenes = scenes
	}

	var features []domain.VectorFeature
	if request.Style != domain.BuildStyleSatellite {
		report(domain.BuildStageDownloadingMapFeatures, "")
		// Only around the track: from as far as the camera is when it sees
		// the rest of the area, the roads would not show, and asking for
		// all of them could be more than the map service answers.
		features, err = s.vectorSource.Features(ctx, detail)
		if err != nil {
			return fail(err)
		}
	}

	temporary, remove, err := s.workspace.NewTemporary()
	if err != nil {
		return fail(err)
	}
	defer func() { _ = remove() }()

	baseImage := filepath.Join(temporary, "base.png")
	switch request.Style {
	case domain.BuildStyleMap:
		if !summary.HasElevation {
			elevationPath = filepath.Join(temporary, "elevation.tif")
			report(domain.BuildStageCroppingElevation, "")
			if err := s.rasterProcessor.CropElevation(ctx, area, elevationPath); err != nil {
				return fail(err)
			}
		}
		report(domain.BuildStageComposingBaseMap, "")
		if err := s.rasterProcessor.Hillshade(ctx, elevationPath, area, baseImage); err != nil {
			return fail(err)
		}
	default:
		report(domain.BuildStageWarpingSatelliteImagery, scenes[0].ID)
		if err := s.rasterProcessor.WarpImagery(ctx, scenes, area, baseImage); err != nil {
			return fail(err)
		}
	}

	if request.Style != domain.BuildStyleMap {
		report(domain.BuildStageComposingBaseMap, "")
	}
	err = s.baseMapComposer.Compose(ctx, domain.ComposeRequest{
		BaseImagePath: baseImage,
		Area:          area,
		Style:         request.Style,
		Labels:        request.Labels,
		Features:      features,
		Destination:   baseMapPath,
		Name:          request.BaseMapName(),
		Attribution:   request.BaseMapAttribution(scenes),
	})
	if err != nil {
		return fail(err)
	}

	report(domain.BuildStageRegistering, request.BaseMapName())
	baseMap, err := s.register(request.BaseMapName(), baseMapPath, request.BaseMapOrigin(scenes), request.Force)
	if err != nil {
		return fail(err)
	}
	summary.BaseMap, summary.HasBaseMap = baseMap, true
	summary.Warnings = domain.BuildWarnings(request.Style, scenes, features)

	return summary, nil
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
