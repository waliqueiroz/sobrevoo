package cli_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/application/mockapplication"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/inbound/cli"
)

// executeGeoDataBuildCommand runs the "geodata build" command against an
// existing temporary file, with geoDataService as its only dependency and
// the build defaults of the configuration (hybrid, place names, a 6 km
// margin, at most 20% cloud), and returns stdout, stderr and the resulting
// error. The service is a test double — this is a unit test of the CLI
// adapter alone (Constitution Principle III), never a real GeoDataService.
func executeGeoDataBuildCommand(t *testing.T, geoDataService application.GeoDataService, extraArgs ...string) (stdout, stderr string, err error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "track.gpx")
	require.NoError(t, os.WriteFile(path, []byte("irrelevant, the service is mocked"), 0o600))

	cmd := cli.NewGeoDataBuildCommand(geoDataService, domain.BuildStyleHybrid, domain.LabelModePlaces, domain.ImagerySentinel, 6, 20)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(append([]string{path}, extraArgs...))

	err = cmd.Execute()

	return out.String(), errOut.String(), err
}

func Test_GeoDataBuildCommand_Args(t *testing.T) {
	t.Run("should return a usage error when no track file argument is given", func(t *testing.T) {
		// given
		cmd := cli.NewGeoDataBuildCommand(nil, domain.BuildStyleHybrid, domain.LabelModePlaces, domain.ImagerySentinel, 6, 20)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"--name", "itaquara"})

		// when
		err := cmd.Execute()

		// then
		require.Error(t, err)
		assert.Equal(t, 2, cli.ExitCode(err))
	})

	t.Run("should return a usage error when --name is missing", func(t *testing.T) {
		// given/when
		_, _, err := executeGeoDataBuildCommand(t, nil)

		// then
		require.Error(t, err)
		assert.Equal(t, 2, cli.ExitCode(err))
		assert.Contains(t, err.Error(), "--name is required")
	})

	t.Run("should return a usage error when a flag value does not parse", func(t *testing.T) {
		// given/when
		_, _, err := executeGeoDataBuildCommand(t, nil, "--name", "itaquara", "--margin", "far")

		// then
		require.Error(t, err)
		assert.Equal(t, 2, cli.ExitCode(err))
	})

	t.Run("should refuse an unknown style as an invalid build request, without calling the service", func(t *testing.T) {
		// given/when: no expectation is set on the mock, so any call to the
		// service would fail the test
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)

		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara", "--style", "watercolor")

		// then
		require.Error(t, err)
		assert.Equal(t, 59, cli.ExitCode(err))
	})

	t.Run("should refuse a negative margin as an invalid build request, without calling the service", func(t *testing.T) {
		// given/when
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)

		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara", "--margin=-1")

		// then
		require.Error(t, err)
		assert.Equal(t, 59, cli.ExitCode(err))
	})
}

func Test_GeoDataBuildCommand_Execute(t *testing.T) {
	t.Run("should build with the defaults, announce each stage on stderr and summarize on stdout", func(t *testing.T) {
		// given
		area := domain.BoundingBox{MinLatitude: -13.2, MaxLatitude: -13.0, MinLongitude: -39.7, MaxLongitude: -39.5}
		summary := domain.GeoDataBuildSummary{
			Area:    area,
			Style:   domain.BuildStyleHybrid,
			Imagery: domain.ImagerySentinel,
			Scenes: []domain.SatelliteScene{
				{ID: "S2A_MSIL2A_20261130", Date: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), CloudCoverPercent: 3.2},
			},
			BaseMap:      domain.GeoDataSource{Name: "itaquara", Path: "/home/user/.sobrevoo/data/itaquara.mbtiles", Type: domain.DataTypeBaseMap, BoundingBox: area},
			HasBaseMap:   true,
			Elevation:    domain.GeoDataSource{Name: "itaquara-elevation", Path: "/home/user/.sobrevoo/data/itaquara-elevation.tif", Type: domain.DataTypeElevation, BoundingBox: area},
			HasElevation: true,
			Warnings:     []string{"few roads were found in the area"},
		}

		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().
			Build(gomock.Any(), gomock.Any(), domain.GeoDataBuildRequest{
				Name:            "itaquara",
				Style:           domain.BuildStyleHybrid,
				Target:          domain.BuildTargetBoth,
				Labels:          domain.LabelModePlaces,
				Imagery:         domain.ImagerySentinel,
				MarginMeters:    6000,
				MaxCloudPercent: 20,
				Force:           false,
			}, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ io.Reader, _ domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error) {
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageChecking})
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageCroppingElevation})
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageSearchingForScene})
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageWarpingSatelliteImagery, Detail: "S2A_MSIL2A_20261130"})
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageRegistering})
				return summary, nil
			})

		// when
		stdout, stderr, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.NoError(t, err)
		assert.Equal(t, 0, cli.ExitCode(err))
		assert.Contains(t, stderr, "Checking\n")
		assert.Contains(t, stderr, "Cropping the elevation\n")
		assert.Contains(t, stderr, "Warping satellite imagery: S2A_MSIL2A_20261130\n")
		assert.NotContains(t, stdout, "Checking")
		assert.Contains(t, stdout, "Area: lat [-13.200000, -13.000000], lon [-39.700000, -39.500000]")
		assert.Contains(t, stdout, "Style: hybrid")
		assert.Contains(t, stdout, "Imagery: sentinel")
		assert.Contains(t, stdout, "Scene: S2A_MSIL2A_20261130 (2026-11-30, 3.2% cloud)")
		assert.Contains(t, stdout, `Base map registered as "itaquara" (/home/user/.sobrevoo/data/itaquara.mbtiles)`)
		assert.Contains(t, stdout, `Elevation registered as "itaquara-elevation" (/home/user/.sobrevoo/data/itaquara-elevation.tif)`)
		assert.Contains(t, stdout, "Warning: few roads were found in the area")
	})

	t.Run("should summarize the surroundings map when the build made one", func(t *testing.T) {
		// given
		detail := domain.BoundingBox{MinLatitude: -13.2, MaxLatitude: -13.0, MinLongitude: -39.7, MaxLongitude: -39.5}
		area := domain.BoundingBox{MinLatitude: -13.6, MaxLatitude: -12.6, MinLongitude: -40.1, MaxLongitude: -39.1}
		date := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
		summary := domain.GeoDataBuildSummary{
			Area: area, DetailArea: detail, Style: domain.BuildStyleSatellite,
			Scenes:     []domain.SatelliteScene{{ID: "S2A_DETAIL", Date: date, CloudCoverPercent: 1}},
			BaseMap:    domain.GeoDataSource{Name: "itaquara", Path: "/data/itaquara.mbtiles", BoundingBox: detail},
			HasBaseMap: true,
			SurroundingsScenes: []domain.SatelliteScene{
				{ID: "A", Date: date, CloudCoverPercent: 1}, {ID: "B", Date: date, CloudCoverPercent: 2}, {ID: "C", Date: date.AddDate(0, 1, 0), CloudCoverPercent: 3},
			},
			Surroundings:    domain.GeoDataSource{Name: "itaquara-surroundings", Path: "/data/itaquara-surroundings.mbtiles", BoundingBox: area},
			HasSurroundings: true,
		}
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(summary, nil)

		// when
		stdout, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.NoError(t, err)
		assert.Contains(t, stdout, "Surroundings imagery: mosaic of 3 scenes, 2026-11-30 to 2026-12-30")
		assert.Contains(t, stdout, `Surroundings map registered as "itaquara-surroundings" (/data/itaquara-surroundings.mbtiles)`)
	})

	t.Run("should pass every flag through to the request, the margin converted to meters", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().
			Build(gomock.Any(), gomock.Any(), domain.GeoDataBuildRequest{
				Name:            "itaquara",
				Style:           domain.BuildStyleMap,
				Target:          domain.BuildTargetElevation,
				Labels:          domain.LabelModeNone,
				Imagery:         domain.ImagerySentinel,
				MarginMeters:    2500,
				MaxCloudPercent: 10,
				Force:           true,
			}, gomock.Any()).
			Return(domain.GeoDataBuildSummary{
				Style:        domain.BuildStyleMap,
				Elevation:    domain.GeoDataSource{Name: "itaquara-elevation", Path: "/data/itaquara-elevation.tif", Type: domain.DataTypeElevation},
				HasElevation: true,
			}, nil)

		// when
		stdout, _, err := executeGeoDataBuildCommand(t, mockedService,
			"--name", "itaquara", "--style", "map", "--only", "elevation",
			"--labels", "none", "--margin", "2.5", "--max-cloud", "10", "--force")

		// then
		require.NoError(t, err)
		assert.Contains(t, stdout, `Elevation registered as "itaquara-elevation"`)
		assert.NotContains(t, stdout, "Base map registered")
		assert.NotContains(t, stdout, "Scene:")
		assert.NotContains(t, stdout, "Style:", "a build of only the elevation has no style to report")
	})

	t.Run("should fail with the generic code when the track file does not exist, without calling the service", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)

		cmd := cli.NewGeoDataBuildCommand(mockedService, domain.BuildStyleHybrid, domain.LabelModePlaces, domain.ImagerySentinel, 6, 20)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{filepath.Join(t.TempDir(), "missing.gpx"), "--name", "itaquara"})

		// when
		err := cmd.Execute()

		// then
		require.Error(t, err)
		assert.Equal(t, 4, cli.ExitCode(err))
	})

	t.Run("should map a name already in use to exit code 8", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrDataSourceNameAlreadyUsed)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 8, cli.ExitCode(err))
	})

	t.Run("should map an unavailable raster tool to exit code 60", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrRasterToolUnavailable)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 60, cli.ExitCode(err))
	})

	t.Run("should map a failed download to exit code 61", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrGeoDataDownloadFailed)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 61, cli.ExitCode(err))
	})

	t.Run("should map no scene found to exit code 62", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrNoSceneFound)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 62, cli.ExitCode(err))
	})

	t.Run("should map an area already covered to exit code 63", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrGeoDataAlreadyCovered)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 63, cli.ExitCode(err))
	})

	t.Run("should map an interrupted build to exit code 64", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrGeoDataBuildInterrupted)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 64, cli.ExitCode(err))
	})

	t.Run("should map a failed build to exit code 65", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(domain.GeoDataBuildSummary{}, domain.ErrGeoDataBuildFailed)

		// when
		_, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara")

		// then
		require.Error(t, err)
		assert.Equal(t, 65, cli.ExitCode(err))
	})
}

func Test_GeoDataBuildCommand_Imagery(t *testing.T) {
	t.Run("should pass --imagery cbers through and mark the estimated cloud in the summary", func(t *testing.T) {
		// given
		area := domain.BoundingBox{MinLatitude: -13.54, MaxLatitude: -13.39, MinLongitude: -40.0, MaxLongitude: -39.85}
		summary := domain.GeoDataBuildSummary{
			Area:    area,
			Style:   domain.BuildStyleHybrid,
			Imagery: domain.ImageryCBERS,
			Scenes: []domain.SatelliteScene{
				{ID: "CBERS4A_WPM_PCA_RGB321_20261108_197_130", Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC),
					Imagery: domain.ImageryCBERS, CloudCoverPercent: 0, CloudCoverEstimated: true},
			},
			BaseMap:    domain.GeoDataSource{Name: "itaquara", Path: "/data/itaquara.mbtiles", BoundingBox: area},
			HasBaseMap: true,
		}
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
		mockedService.EXPECT().
			Build(gomock.Any(), gomock.Any(), domain.GeoDataBuildRequest{
				Name:            "itaquara",
				Style:           domain.BuildStyleHybrid,
				Target:          domain.BuildTargetBoth,
				Labels:          domain.LabelModePlaces,
				Imagery:         domain.ImageryCBERS,
				MarginMeters:    6000,
				MaxCloudPercent: 20,
				Force:           false,
			}, gomock.Any()).
			Return(summary, nil)

		// when
		stdout, _, err := executeGeoDataBuildCommand(t, mockedService, "--name", "itaquara", "--imagery", "cbers")

		// then
		require.NoError(t, err)
		assert.Contains(t, stdout, "Imagery: cbers")
		assert.Contains(t, stdout, "Scene: CBERS4A_WPM_PCA_RGB321_20261108_197_130 (2026-11-08, about 0.0% cloud, estimated)")
	})

	t.Run("should refuse --style map with --imagery cbers as an invalid build request, without calling the service", func(t *testing.T) {
		// given/when
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)

		_, _, err := executeGeoDataBuildCommand(t, mockedService,
			"--name", "itaquara", "--style", "map", "--imagery", "cbers")

		// then
		require.Error(t, err)
		assert.Equal(t, 59, cli.ExitCode(err))
		assert.Contains(t, err.Error(), "map style")
	})

	t.Run("should refuse an unknown imagery as an invalid build request, without calling the service", func(t *testing.T) {
		// given/when
		mockCtrl := gomock.NewController(t)
		mockedService := mockapplication.NewMockGeoDataService(mockCtrl)

		_, _, err := executeGeoDataBuildCommand(t, mockedService,
			"--name", "itaquara", "--imagery", "landsat")

		// then
		require.Error(t, err)
		assert.Equal(t, 59, cli.ExitCode(err))
	})
}
