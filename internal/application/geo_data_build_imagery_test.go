package application_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/builddomain"
)

// The CBERS-4A scenarios of stage 21: a track where the
// INPE archive has scenes, and the declared fallback to Sentinel-2 when it
// has none usable.

// southAmericaDetail is the detail area of the scenarios' track around
// Itaquara — (-13.47, -39.94) to (-13.46, -39.93) — grown by the 6 km
// margin every scenario asks for.
func southAmericaDetail(t *testing.T) domain.BoundingBox {
	t.Helper()
	route := domain.Route{Points: []domain.TrackPoint{
		builddomain.NewTrackPointBuilder().WithLatitude(-13.47).WithLongitude(-39.94).Build(),
		builddomain.NewTrackPointBuilder().WithLatitude(-13.46).WithLongitude(-39.93).Build(),
	}}
	area, err := route.BoundingBox().Expanded(6000)
	require.NoError(t, err)
	return area
}

// expectSouthAmericaTrack is a cleaned track around Itaquara and a default
// flight that sees no more than the track with its margin.
func (m *buildMocks) expectSouthAmericaTrack() {
	points := []domain.TrackPoint{
		builddomain.NewTrackPointBuilder().WithLatitude(-13.47).WithLongitude(-39.94).Build(),
		builddomain.NewTrackPointBuilder().WithLatitude(-13.46).WithLongitude(-39.93).Build(),
	}
	m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{Route: domain.Route{Points: points}}, nil)
	m.plan = domain.CameraPlan{Frames: []domain.CameraFrame{
		{MarkerLatitude: -13.465, MarkerLongitude: -39.935, CameraToMarkerDistance: 1000},
	}}
}

// cbersScene is a CBERS-4A scene covering the scenarios' detail area, with
// its cloud estimated from the thumbnail.
func cbersScene() domain.SatelliteScene {
	return domain.SatelliteScene{
		ID:                  "CBERS4A_WPM_PCA_RGB321_20261108_197_130",
		Date:                time.Date(2026, time.November, 8, 0, 0, 0, 0, time.UTC),
		Imagery:             domain.ImageryCBERS,
		CloudCoverPercent:   0,
		CloudCoverEstimated: true,
		ImageURL:            "https://example.invalid/cbers.tif",
		Footprint: domain.BoundingBox{
			MinLatitude: -14.1, MaxLatitude: -12.9,
			MinLongitude: -40.6, MaxLongitude: -39.3,
		},
	}
}

// sentinelSceneSA is a Sentinel-2 scene covering the same area.
func sentinelSceneSA() domain.SatelliteScene {
	scene := coveringScene(3)
	scene.Imagery = domain.ImagerySentinel
	scene.Footprint = domain.BoundingBox{
		MinLatitude: -14.1, MaxLatitude: -12.9,
		MinLongitude: -40.6, MaxLongitude: -39.3,
	}
	return scene
}

// cbersRequest is a hybrid build of only the base map asking for CBERS-4A.
func cbersRequest(t *testing.T) domain.GeoDataBuildRequest {
	t.Helper()
	request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid,
		domain.BuildTargetBaseMap, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)
	require.NoError(t, err)
	return request
}

// expectDetailBuilt is the rest of a detail-only hybrid build once the
// scenes are chosen: features, warp, compose (captured) and registration.
func (m *buildMocks) expectDetailBuilt(t *testing.T, area domain.BoundingBox, scenes []domain.SatelliteScene, composed *domain.ComposeRequest) {
	t.Helper()
	m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(buildRoads(25), nil)
	m.expectTemporary()
	m.raster.EXPECT().WarpImagery(gomock.Any(), scenes, area, buildBaseImagePath).Return(nil)
	m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, request domain.ComposeRequest) error {
			*composed = request
			return nil
		})
	m.repository.EXPECT().FindByName("itaquara").Return(domain.GeoDataSource{}, false, nil)
	m.inspector.EXPECT().Inspect(buildBaseMapPath).Return(domain.InspectedGeoData{
		Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
	}, nil)
	m.expectSaves(1)
}

func Test_geoDataService_Build_Imagery(t *testing.T) {
	t.Run("should build the detail map from CBERS-4A when a usable scene covers it", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)
		scene := cbersScene()

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		var composed domain.ComposeRequest
		m.expectDetailBuilt(t, detail, []domain.SatelliteScene{scene}, &composed)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.ImageryCBERS, summary.Imagery)
		assert.Equal(t, []domain.SatelliteScene{scene}, summary.Scenes)
		assert.Empty(t, summary.Warnings)
		assert.Equal(t, domain.ImageryCBERS, composed.Imagery,
			"the composer color-corrects the CBERS canvas")
		assert.Equal(t, "Imagem CBERS-4A/WPM © INPE (CC BY 4.0); © OpenStreetMap contributors",
			composed.Attribution)
		require.Len(t, m.saved, 1)
		assert.Equal(t,
			"built by geodata build: CBERS-4A CBERS4A_WPM_PCA_RGB321_20261108_197_130 2026-11-08 + OpenStreetMap (hybrid)",
			m.saved[0].Origin)
	})

	t.Run("should fall back to Sentinel-2, declared, when the archive has no usable scene", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)
		scene := sentinelSceneSA()

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).Return(nil, nil)
		m.catalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		var composed domain.ComposeRequest
		m.expectDetailBuilt(t, detail, []domain.SatelliteScene{scene}, &composed)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.ImageryCBERS, summary.Imagery, "what was asked for")
		assert.Equal(t, []domain.SatelliteScene{scene}, summary.Scenes, "what was used")
		require.NotEmpty(t, summary.Warnings)
		assert.Contains(t, summary.Warnings[0], "no usable CBERS-4A scene")
		assert.Contains(t, summary.Warnings[0], "sparse")
		assert.Contains(t, summary.Warnings[0], "Sentinel-2")
		assert.Equal(t, domain.ImagerySentinel, composed.Imagery,
			"no CBERS color correction on a Sentinel-2 canvas")
		require.Len(t, m.saved, 1)
		assert.Contains(t, m.saved[0].Origin, "Sentinel-2")
		assert.Contains(t, m.saved[0].Origin, "CBERS-4A was asked for")
	})

	t.Run("should fall back, declared, when the INPE catalog cannot be reached", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)
		scene := sentinelSceneSA()

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return(nil, fmt.Errorf("%w: asking the INPE catalog", domain.ErrGeoDataDownloadFailed))
		m.catalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		var composed domain.ComposeRequest
		m.expectDetailBuilt(t, detail, []domain.SatelliteScene{scene}, &composed)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		require.NoError(t, err)
		require.NotEmpty(t, summary.Warnings)
		assert.Contains(t, summary.Warnings[0], "INPE catalog could not be reached")
		assert.Equal(t, []domain.SatelliteScene{scene}, summary.Scenes)
	})

	t.Run("should ask the catalog and fall back when no scene covers an area outside the archive extent", func(t *testing.T) {
		// given the scenarios' usual track, in Europe: no region box is
		// embedded, so the catalog is asked and answers with no scene
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		scene := coveringScene(3)

		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return(nil, nil)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		var composed domain.ComposeRequest
		m.expectDetailBuilt(t, area, []domain.SatelliteScene{scene}, &composed)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		require.NoError(t, err)
		require.NotEmpty(t, summary.Warnings)
		assert.Contains(t, summary.Warnings[0], "no CBERS-4A scene covers the detail area")
		assert.Contains(t, summary.Warnings[0], "Sentinel-2")
	})

	t.Run("should name --imagery sentinel when reading the chosen CBERS scene fails", func(t *testing.T) {
		// given a usable CBERS scene whose window the raster processor
		// cannot read from the INPE server: the fallback covers the
		// search, not the read, so the build fails — saying how the
		// same area is built from Sentinel-2
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)
		scene := cbersScene()

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		m.vector.EXPECT().Features(gomock.Any(), detail, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{scene}, detail, buildBaseImagePath).
			Return(fmt.Errorf("%w: reading the scene window", domain.ErrGeoDataDownloadFailed))

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.Contains(t, err.Error(), "--imagery sentinel builds the same detail area from Sentinel-2")
	})

	t.Run("should never fall back on an interruption", func(t *testing.T) {
		// given: the Sentinel-2 catalog has no expectation, so falling
		// back would fail the test
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return(nil, domain.ErrGeoDataBuildInterrupted)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), cbersRequest(t), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})

	t.Run("should keep the surroundings on Sentinel-2 and warn about the seam", func(t *testing.T) {
		// given a default flight that sees far past the margin
		m := newBuildMocks(t)
		detail := southAmericaDetail(t)
		m.plan = domain.CameraPlan{Frames: []domain.CameraFrame{
			{MarkerLatitude: -13.465, MarkerLongitude: -39.935, CameraToMarkerDistance: 50000},
		}}
		// the track is set by expectSouthAmericaTrack, which also sets the
		// plan; set the wide plan after it
		scene := cbersScene()
		surroundingsScene := sentinelSceneSA()
		surroundingsScene.ID = "S2B_SURROUNDINGS"
		surroundingsScene.Footprint = domain.BoundingBox{
			MinLatitude: -15, MaxLatitude: -12, MinLongitude: -41, MaxLongitude: -39,
		}

		m.expectProbe()
		m.expectSouthAmericaTrack()
		m.plan = domain.CameraPlan{Frames: []domain.CameraFrame{
			{MarkerLatitude: -13.465, MarkerLongitude: -39.935, CameraToMarkerDistance: 50000},
		}}
		area, err := domain.BuildArea(detail, m.plan.AreaOfInterest(buildSliceTuning))
		require.NoError(t, err)
		require.NotEqual(t, detail, area)

		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.cbersCatalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).
			Return([]domain.SatelliteScene{scene}, nil)
		m.vector.EXPECT().Features(gomock.Any(), detail, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{scene}, detail, buildBaseImagePath).Return(nil)
		var composed []domain.ComposeRequest
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, request domain.ComposeRequest) error {
				composed = append(composed, request)
				return nil
			}).Times(2)
		m.repository.EXPECT().FindByName("itaquara").Return(domain.GeoDataSource{}, false, nil)
		m.inspector.EXPECT().Inspect(buildBaseMapPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: detail,
		}, nil)
		// the surroundings ask the Sentinel-2 catalog, never the CBERS one
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).
			Return([]domain.SatelliteScene{surroundingsScene}, nil)
		m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{surroundingsScene}, area,
			buildTemporary+"/surroundings.png").Return(nil)
		m.repository.EXPECT().FindByName("itaquara-surroundings").Return(domain.GeoDataSource{}, false, nil)
		m.inspector.EXPECT().Inspect(buildSurroundingsPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
		}, nil)
		m.expectSaves(2)

		// when
		request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid,
			domain.BuildTargetBaseMap, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)
		require.NoError(t, err)
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), request, nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasSurroundings)
		require.Len(t, composed, 2)
		assert.Equal(t, domain.ImageryCBERS, composed[0].Imagery)
		assert.Equal(t, domain.ImagerySentinel, composed[1].Imagery)
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026", composed[1].Attribution)
		require.NotEmpty(t, summary.Warnings)
		assert.Contains(t, summary.Warnings[len(summary.Warnings)-1], "colors may differ where they meet")
	})
}
