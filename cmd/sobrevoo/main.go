// Command sobrevoo is Sobrevoo's CLI entrypoint: the composition root that
// wires the concrete adapters (outbound and inbound) around the core use
// cases. This is the only place allowed to know about every concrete piece
// at once.
package main

import (
	"fmt"
	"os"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/infra/inbound/cli"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/basemapcomposer"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/basemapreader"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/cachedir"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/config"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/earthsearch"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/elevationreader"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/filechecker"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/fileremover"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/gdal"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/geodatainspector"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/geofabrik"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/inpe"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/jsonfile"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/photofile"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/pngfile"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/simplifier"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/smoother"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/tiledecoder"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/trackparser"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/videoencoder"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/videofile"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/workingdir"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/zipfile"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}

	parser := trackparser.NewGPX()
	douglasPeucker := simplifier.NewDouglasPeucker()
	catmullRom := smoother.NewCatmullRom()
	trackService := application.NewTrackService(parser, douglasPeucker, catmullRom, cfg.MinPoints, cfg.MaxPlausibleSpeedKmh)

	cameraPlanExporter := jsonfile.NewCameraPlanExporter()
	cameraPlanReader := jsonfile.NewCameraPlanReader()
	cameraPlanService := application.NewCameraPlanService(trackService, cameraPlanExporter, cameraPlanReader, domainCameraTuning(cfg.CameraTuning))

	workspace := workingdir.NewOS()

	geoDataInspector := geodatainspector.New()
	elevationReader := elevationreader.NewGeoTIFF()
	geoDataRepository := jsonfile.NewGeoDataRepository(cfg.RegistryPath)
	geoDataFileChecker := filechecker.NewOS()
	// "geodata build" (018-geo-data-build) is the one use case that goes to
	// the network and to an external tool besides the video encoder: the
	// scene catalog, the vector source and the raster processor are only
	// ever exercised by it, and the GDAL programs are looked for when it
	// runs, never at startup — who never builds needs no GDAL installed.
	sceneCatalog := earthsearch.NewCatalog()
	vectorSource := geofabrik.NewSource(cfg.CacheDirectory)
	rasterProcessor := gdal.NewProcessor(cfg.CacheDirectory)
	baseMapComposer := basemapcomposer.New()
	geoDataService := application.NewGeoDataService(geoDataRepository, geoDataInspector, geoDataFileChecker, trackService, elevationReader,
		application.GeoDataBuildDependencies{
			SceneCatalog:      sceneCatalog,
			CbersSceneCatalog: inpe.NewCatalog(),
			VectorSource:      vectorSource,
			RasterProcessor:   rasterProcessor,
			BaseMapComposer:   baseMapComposer,
			Workspace:         workspace,
			DataDirectory:     cfg.DataDirectory,
			FileRemover:       fileremover.NewOS(),
			// the build covers what "fly" sees with its own defaults
			CameraPlanService: cameraPlanService,
			DefaultPlan:       domainPlanParameters(cfg.PlanDefaults, cfg.DefaultLevel),
			SliceTuning:       domainSliceTuning(cfg.SliceTuning),
		})

	baseMapReader := basemapreader.NewMBTiles()
	geoSliceExporter := zipfile.NewGeoSliceExporter()
	geoSliceReader := zipfile.NewGeoSliceReader()
	geoSliceService := application.NewGeoSliceService(geoDataRepository, geoDataFileChecker, baseMapReader, elevationReader, geoSliceExporter, geoSliceReader, domainSliceTuning(cfg.SliceTuning), domainCameraTuning(cfg.CameraTuning))

	defaultResolution, err := domainRenderResolution(cfg.RenderDefaults)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	defaultAppearance, err := domainAppearance(cfg.RenderDefaults)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	defaultOverlay, err := domainOverlayConfig(cfg.RenderDefaults)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	tileDecoder := tiledecoder.NewRaster()
	frameExporter := pngfile.NewFrameExporter()
	frameRepository := pngfile.NewFrameRepository()
	frameService := application.NewFrameService(tileDecoder, frameRepository, frameExporter, domainRenderTuning(cfg.RenderTuning), domainSliceTuning(cfg.SliceTuning))

	videoEncoder := videoencoder.NewFFmpeg(cfg.FFmpegBinary)
	videoExporter := videofile.NewVideoExporter()
	videoService := application.NewVideoService(frameRepository, videoEncoder, videoExporter)

	photoService := application.NewPhotoService(photofile.NewReader())
	flightService := application.NewFlightService(cameraPlanService, geoSliceService, frameService, videoService, photoService, workspace)

	geoDataCommand := cli.NewGeoDataCommand()
	geoDataCommand.AddCommand(cli.NewGeoDataRegisterCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataCheckCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataListCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataRemoveCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataClearCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataSliceCommand(cameraPlanService, geoSliceService))
	geoDataCommand.AddCommand(cli.NewGeoDataElevationCommand(geoDataService))
	geoDataCommand.AddCommand(cli.NewGeoDataBuildCommand(geoDataService,
		domainBuildStyle(cfg.BuildDefaults.Style), domainLabelMode(cfg.BuildDefaults.Labels),
		domainImagerySource(cfg.BuildDefaults.Imagery),
		cfg.BuildDefaults.MarginKilometers, cfg.BuildDefaults.MaxCloudPercent))

	cacheService := application.NewCacheService(cachedir.New(cfg.CacheDirectory))
	cacheCommand := cli.NewCacheCommand()
	cacheCommand.AddCommand(cli.NewCacheListCommand(cacheService, cfg.CacheDirectory))
	cacheCommand.AddCommand(cli.NewCacheClearCommand(cacheService))

	renderCommand := cli.NewRenderCommand()
	renderCommand.AddCommand(cli.NewRenderFrameCommand(cameraPlanService, geoSliceService, frameService, photoService, defaultResolution, defaultAppearance, defaultOverlay, domainPhotoConfig(cfg.PhotoDefaults)))
	renderCommand.AddCommand(cli.NewRenderAllCommand(cameraPlanService, geoSliceService, frameService, photoService, defaultResolution, defaultAppearance, defaultOverlay, domainPhotoConfig(cfg.PhotoDefaults)))

	root := cli.NewRootCommand(resolveVersion())
	root.AddCommand(cli.NewInspectCommand(trackService, domainLevel(cfg.DefaultLevel)))
	root.AddCommand(cli.NewPlanCommand(cameraPlanService, domainPlanParameters(cfg.PlanDefaults, cfg.DefaultLevel)))
	root.AddCommand(geoDataCommand)
	root.AddCommand(cacheCommand)
	root.AddCommand(renderCommand)
	root.AddCommand(cli.NewVideoCommand(cameraPlanService, videoService, domainVideoQuality(cfg.VideoDefaults.Quality)))
	root.AddCommand(cli.NewFlightCommand(flightService, domainPlanParameters(cfg.PlanDefaults, cfg.DefaultLevel), defaultResolution, defaultAppearance, defaultOverlay, domainVideoQuality(cfg.VideoDefaults.Quality), domainPhotoConfig(cfg.PhotoDefaults)))

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return cli.ExitCode(err)
	}

	return 0
}
