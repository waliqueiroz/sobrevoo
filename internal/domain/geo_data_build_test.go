package domain_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/builddomain"
)

func Test_NewGeoDataBuildRequest(t *testing.T) {
	t.Run("should build the request from valid values", func(t *testing.T) {
		// given / when
		request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.GeoDataBuildRequest{
			Name:            "itaquara",
			Style:           domain.BuildStyleHybrid,
			Target:          domain.BuildTargetBoth,
			Labels:          domain.LabelModePlaces,
			Imagery:         domain.ImagerySentinel,
			MarginMeters:    6000,
			MaxCloudPercent: 20,
			Force:           false,
		}, request)
	})

	t.Run("should refuse an empty name", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a name that is only spaces", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("   ", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a name with a path separator, since it becomes a file name", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("bahia/itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "bahia/itaquara")
	})

	t.Run("should refuse an unknown style, saying the accepted ones", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyle("watercolor"), domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "watercolor")
		assert.ErrorContains(t, err, "hybrid")
	})

	t.Run("should refuse an unknown target", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTarget("everything"), domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse an unknown label mode", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelMode("streets"), domain.ImagerySentinel, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a negative margin", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, -1, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a margin that is not a number", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, math.NaN(), 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should accept a zero margin", func(t *testing.T) {
		// given / when
		request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleMap, domain.BuildTargetBaseMap, domain.LabelModeNone, domain.ImagerySentinel, 0, 20, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, 0.0, request.MarginMeters)
	})

	t.Run("should refuse a cloud limit above 100 percent", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 101, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a negative cloud limit", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, -5, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse a cloud limit that is not a number", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, math.NaN(), false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})
}

func Test_GeoDataBuildRequest_Names(t *testing.T) {
	t.Run("should name the base map after the request and the elevation after it too", func(t *testing.T) {
		// given
		request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
		require.NoError(t, err)

		// when / then
		assert.Equal(t, "itaquara", request.BaseMapName())
		assert.Equal(t, "itaquara-elevation", request.ElevationName())
	})
}

func Test_BuildTarget_Includes(t *testing.T) {
	t.Run("should include both files for the both target", func(t *testing.T) {
		// given / when / then
		assert.True(t, domain.BuildTargetBoth.IncludesBaseMap())
		assert.True(t, domain.BuildTargetBoth.IncludesElevation())
	})

	t.Run("should include only the base map for the base-map target", func(t *testing.T) {
		// given / when / then
		assert.True(t, domain.BuildTargetBaseMap.IncludesBaseMap())
		assert.False(t, domain.BuildTargetBaseMap.IncludesElevation())
	})

	t.Run("should include only the elevation for the elevation target", func(t *testing.T) {
		// given / when / then
		assert.False(t, domain.BuildTargetElevation.IncludesBaseMap())
		assert.True(t, domain.BuildTargetElevation.IncludesElevation())
	})
}

// buildArea is the area the scene and conflict scenarios build for.
var buildArea = domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

func scene(id string, cloud float64, footprint domain.BoundingBox) domain.SatelliteScene {
	return domain.SatelliteScene{
		ID:                id,
		Date:              time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC),
		CloudCoverPercent: cloud,
		ImageURL:          "https://example.invalid/" + id + ".tif",
		Footprint:         footprint,
	}
}

func Test_SelectScenes(t *testing.T) {
	covering := domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 9, MaxLongitude: 12}

	t.Run("should pick the least cloudy scene that covers the whole area", func(t *testing.T) {
		// given
		cloudier := scene("cloudier", 15, covering)
		clearer := scene("clearer", 3, covering)

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{cloudier, clearer}, buildArea)

		// then
		require.Len(t, selected, 1)
		assert.Equal(t, "clearer", selected[0].ID)
	})

	t.Run("should skip a clearer scene that does not cover the area", func(t *testing.T) {
		// given
		partial := scene("partial", 1, domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 10.5})
		whole := scene("whole", 12, covering)

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{partial, whole}, buildArea)

		// then
		require.Len(t, selected, 1)
		assert.Equal(t, "whole", selected[0].ID)
	})

	t.Run("should pick two complementary scenes when none covers alone", func(t *testing.T) {
		// given
		west := scene("west", 4, domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 9, MaxLongitude: 10.6})
		east := scene("east", 6, domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 10.4, MaxLongitude: 12})

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{east, west}, buildArea)

		// then
		require.Len(t, selected, 2)
		assert.Equal(t, "west", selected[0].ID)
		assert.Equal(t, "east", selected[1].ID)
	})

	t.Run("should not pick two scenes that leave a gap in the middle", func(t *testing.T) {
		// given: the corners are covered, the middle strip is not
		west := scene("west", 4, domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 9, MaxLongitude: 10.4})
		east := scene("east", 6, domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 10.6, MaxLongitude: 12})

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{west, east}, buildArea)

		// then
		assert.Nil(t, selected)
	})

	t.Run("should skip a clearer scene whose diagonal outline misses a corner its box contains", func(t *testing.T) {
		// given a scene whose box contains the area but whose outline is
		// the triangle below the diagonal of the area, so the north-east
		// corner of the area has no imagery
		diagonal := scene("diagonal", 1, covering)
		diagonal.Outline = []domain.FootprintPolygon{{Outer: []domain.Coordinate{
			{Latitude: 40, Longitude: 10},
			{Latitude: 40, Longitude: 11},
			{Latitude: 41, Longitude: 10},
		}}}
		whole := scene("whole", 12, covering)

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{diagonal, whole}, buildArea)

		// then
		require.Len(t, selected, 1)
		assert.Equal(t, "whole", selected[0].ID)
	})

	t.Run("should pick two scenes whose diagonal outlines together cover the area", func(t *testing.T) {
		// given two triangles that split the area along its diagonal,
		// each missing the half the other holds
		below := scene("below", 4, covering)
		below.Outline = []domain.FootprintPolygon{{Outer: []domain.Coordinate{
			{Latitude: 40, Longitude: 10},
			{Latitude: 40, Longitude: 11},
			{Latitude: 41, Longitude: 10},
		}}}
		above := scene("above", 6, covering)
		above.Outline = []domain.FootprintPolygon{{Outer: []domain.Coordinate{
			{Latitude: 41, Longitude: 11},
			{Latitude: 40, Longitude: 11},
			{Latitude: 41, Longitude: 10},
		}}}

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{above, below}, buildArea)

		// then
		require.Len(t, selected, 2)
		assert.Equal(t, "below", selected[0].ID)
		assert.Equal(t, "above", selected[1].ID)
	})

	t.Run("should not pick a scene whose outline has a hole over the area", func(t *testing.T) {
		// given
		holed := scene("holed", 1, covering)
		holed.Outline = []domain.FootprintPolygon{{
			Outer: []domain.Coordinate{
				{Latitude: 39, Longitude: 9},
				{Latitude: 39, Longitude: 12},
				{Latitude: 42, Longitude: 12},
				{Latitude: 42, Longitude: 9},
			},
			Holes: [][]domain.Coordinate{{
				{Latitude: 40.4, Longitude: 10.4},
				{Latitude: 40.4, Longitude: 10.6},
				{Latitude: 40.6, Longitude: 10.6},
				{Latitude: 40.6, Longitude: 10.4},
			}},
		}}

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{holed}, buildArea)

		// then
		assert.Nil(t, selected)
	})

	t.Run("should pick a scene whose outline is two polygons that together cover the area", func(t *testing.T) {
		// given a footprint split in two halves, as a MultiPolygon
		split := scene("split", 3, covering)
		split.Outline = []domain.FootprintPolygon{
			{Outer: []domain.Coordinate{
				{Latitude: 40, Longitude: 10},
				{Latitude: 40, Longitude: 10.5},
				{Latitude: 41, Longitude: 10.5},
				{Latitude: 41, Longitude: 10},
			}},
			{Outer: []domain.Coordinate{
				{Latitude: 40, Longitude: 10.5},
				{Latitude: 40, Longitude: 11},
				{Latitude: 41, Longitude: 11},
				{Latitude: 41, Longitude: 10.5},
			}},
		}

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{split}, buildArea)

		// then
		require.Len(t, selected, 1)
		assert.Equal(t, "split", selected[0].ID)
	})

	t.Run("should return nothing when there are no scenes", func(t *testing.T) {
		// given / when
		selected := domain.SelectScenes(nil, buildArea)

		// then
		assert.Nil(t, selected)
	})

	t.Run("should leave the given scenes in their order", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{scene("cloudier", 15, covering), scene("clearer", 3, covering)}

		// when
		domain.SelectScenes(scenes, buildArea)

		// then
		assert.Equal(t, "cloudier", scenes[0].ID)
		assert.Equal(t, "clearer", scenes[1].ID)
	})
}

func Test_BoundingBox_Expanded(t *testing.T) {
	t.Run("should grow the box by the margin on every side", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

		// when
		expanded, err := box.Expanded(domain.MetersPerDegree)

		// then: one degree of latitude on each side, and more than a degree
		// of longitude, which is shorter at this latitude
		require.NoError(t, err)
		assert.InDelta(t, 39, expanded.MinLatitude, 1e-9)
		assert.InDelta(t, 42, expanded.MaxLatitude, 1e-9)
		assert.Less(t, expanded.MinLongitude, 9.0)
		assert.Greater(t, expanded.MaxLongitude, 12.0)
		assert.InDelta(t, 10-expanded.MinLongitude, expanded.MaxLongitude-11, 1e-9)
		assert.False(t, expanded.CrossesAntimeridian)
	})

	t.Run("should return the box itself for a zero margin", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

		// when
		expanded, err := box.Expanded(0)

		// then
		require.NoError(t, err)
		assert.Equal(t, box, expanded)
	})

	t.Run("should refuse a box crossing the antimeridian", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: -17, MaxLatitude: -16, MinLongitude: 179, MaxLongitude: -179, CrossesAntimeridian: true}

		// when
		_, err := box.Expanded(6000)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "antimeridian")
	})

	t.Run("should refuse an expansion that would cross the antimeridian", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 179.9, MaxLongitude: 179.99}

		// when
		_, err := box.Expanded(60000)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "antimeridian")
	})

	t.Run("should refuse an expansion that would reach a pole", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: 88, MaxLatitude: 89.9, MinLongitude: 10, MaxLongitude: 11}

		// when
		_, err := box.Expanded(60000)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "pole")
	})

	t.Run("should refuse a negative margin", func(t *testing.T) {
		// given
		box := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

		// when
		_, err := box.Expanded(-1)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})
}

func Test_GeoDataBuildRequest_EnsureAreaWithinLimit(t *testing.T) {
	request, err := domain.NewGeoDataBuildRequest("passeio", domain.BuildStyleHybrid,
		domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
	require.NoError(t, err)

	t.Run("should accept the area of an ordinary track", func(t *testing.T) {
		// given an area of about 85 by 111 km
		area := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

		// when
		err := request.EnsureAreaWithinLimit(area)

		// then
		assert.NoError(t, err)
	})

	t.Run("should accept a long, thin corridor", func(t *testing.T) {
		// given an area about 2,226 km long and 11 km tall: a very long
		// track is not what the limit refuses
		area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 0.1, MinLongitude: 0, MaxLongitude: 20}

		// when
		err := request.EnsureAreaWithinLimit(area)

		// then
		assert.NoError(t, err)
	})

	t.Run("should accept what the camera of a long ride sees", func(t *testing.T) {
		// given an area of about 223 by 223 km, some 49,700 square
		// kilometers: the opening of a ride whose bounding box is some
		// 25 km across sees about this much
		area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 2, MinLongitude: 0, MaxLongitude: 2}

		// when
		err := request.EnsureAreaWithinLimit(area)

		// then
		assert.NoError(t, err)
	})

	t.Run("should refuse an area past the limit, saying its size and the way out", func(t *testing.T) {
		// given an area of about 334 by 334 km, some 111,000 square
		// kilometers
		area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 3, MinLongitude: 0, MaxLongitude: 3}

		// when
		err := request.EnsureAreaWithinLimit(area)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "square kilometers")
		assert.ErrorContains(t, err, "100000")
		assert.ErrorContains(t, err, "split the track")
	})
}

func Test_GeoDataBuildRequest_EnsureNoConflicts(t *testing.T) {
	request := func(target domain.BuildTarget, force bool) domain.GeoDataBuildRequest {
		built, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, target, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, force)
		require.NoError(t, err)
		return built
	}
	covering := domain.BoundingBox{MinLatitude: 39, MaxLatitude: 42, MinLongitude: 9, MaxLongitude: 12}

	t.Run("should accept an empty registry", func(t *testing.T) {
		// given / when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, nil, nil)

		// then
		assert.NoError(t, err)
	})

	t.Run("should refuse a base map name that is already registered", func(t *testing.T) {
		// given
		registered := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("itaquara").Build()}

		// when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, registered, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNameAlreadyUsed)
		assert.ErrorContains(t, err, "itaquara")
	})

	t.Run("should refuse an elevation name that is already registered", func(t *testing.T) {
		// given
		registered := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("itaquara-elevation").WithType(domain.DataTypeElevation).Build()}

		// when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, registered, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNameAlreadyUsed)
		assert.ErrorContains(t, err, "itaquara-elevation")
	})

	t.Run("should not mind a used name the target does not build", func(t *testing.T) {
		// given: the base map name is taken, but only the elevation is built
		registered := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("itaquara").Build()}

		// when
		err := request(domain.BuildTargetElevation, false).EnsureNoConflicts(buildArea, registered, nil)

		// then
		assert.NoError(t, err)
	})

	t.Run("should refuse when an available base map already covers the area", func(t *testing.T) {
		// given
		available := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("europa").WithType(domain.DataTypeBaseMap).WithBoundingBox(covering).Build()}

		// when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, available, available)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataAlreadyCovered)
		assert.ErrorContains(t, err, "europa")
	})

	t.Run("should refuse when an available elevation already covers the area and the elevation is requested", func(t *testing.T) {
		// given
		available := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("relevo").WithType(domain.DataTypeElevation).WithBoundingBox(covering).Build()}

		// when
		err := request(domain.BuildTargetElevation, false).EnsureNoConflicts(buildArea, available, available)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataAlreadyCovered)
	})

	t.Run("should not mind a covering source of a type the target does not build", func(t *testing.T) {
		// given: a covering elevation, but only the base map is built
		available := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("relevo").WithType(domain.DataTypeElevation).WithBoundingBox(covering).Build()}

		// when
		err := request(domain.BuildTargetBaseMap, false).EnsureNoConflicts(buildArea, available, available)

		// then
		assert.NoError(t, err)
	})

	t.Run("should not mind a covering source whose file is gone", func(t *testing.T) {
		// given: registered, but not among the available ones
		registered := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("europa").WithType(domain.DataTypeBaseMap).WithBoundingBox(covering).Build()}

		// when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, registered, nil)

		// then
		assert.NoError(t, err)
	})

	t.Run("should not mind a source that covers only part of the area", func(t *testing.T) {
		// given
		partial := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 40.5, MinLongitude: 10, MaxLongitude: 11}
		available := []domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().WithName("pedaco").WithType(domain.DataTypeBaseMap).WithBoundingBox(partial).Build()}

		// when
		err := request(domain.BuildTargetBoth, false).EnsureNoConflicts(buildArea, available, available)

		// then
		assert.NoError(t, err)
	})

	t.Run("should accept used names and covering sources when forced", func(t *testing.T) {
		// given
		registered := []domain.GeoDataSource{
			builddomain.NewGeoDataSourceBuilder().WithName("itaquara").WithType(domain.DataTypeBaseMap).WithBoundingBox(covering).Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("itaquara-elevation").WithType(domain.DataTypeElevation).WithBoundingBox(covering).Build(),
		}

		// when
		err := request(domain.BuildTargetBoth, true).EnsureNoConflicts(buildArea, registered, registered)

		// then
		assert.NoError(t, err)
	})
}

func Test_GeoDataBuildRequest_EnsureDestinationsFree(t *testing.T) {
	t.Run("should accept when no destination file is there", func(t *testing.T) {
		// given
		request, err := domain.NewGeoDataBuildRequest("passeio", domain.BuildStyleHybrid,
			domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
		require.NoError(t, err)

		// when
		err = request.EnsureDestinationsFree(nil)

		// then
		assert.NoError(t, err)
	})

	t.Run("should refuse a destination file already there, naming it", func(t *testing.T) {
		// given
		request, err := domain.NewGeoDataBuildRequest("passeio", domain.BuildStyleHybrid,
			domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
		require.NoError(t, err)

		// when
		err = request.EnsureDestinationsFree([]string{"/data/passeio.mbtiles"})

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataAlreadyCovered)
		assert.ErrorContains(t, err, "/data/passeio.mbtiles")
		assert.ErrorContains(t, err, "--force")
	})

	t.Run("should accept a destination file already there when forced", func(t *testing.T) {
		// given
		request, err := domain.NewGeoDataBuildRequest("passeio", domain.BuildStyleHybrid,
			domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, true)
		require.NoError(t, err)

		// when
		err = request.EnsureDestinationsFree([]string{"/data/passeio.mbtiles"})

		// then
		assert.NoError(t, err)
	})
}

func Test_GeoDataBuildRequest_AttributionAndOrigin(t *testing.T) {
	request := func(style domain.BuildStyle) domain.GeoDataBuildRequest {
		built, err := domain.NewGeoDataBuildRequest("itaquara", style, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
		require.NoError(t, err)
		return built
	}
	one := []domain.SatelliteScene{scene("S2A_MSIL2A_20261130", 3, buildArea)}

	t.Run("should credit the satellite data and OpenStreetMap for the hybrid style", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026; © OpenStreetMap contributors",
			request(domain.BuildStyleHybrid).BaseMapAttribution(one))
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20261130 2026-11-30 + OpenStreetMap (hybrid)",
			request(domain.BuildStyleHybrid).BaseMapOrigin(one))
	})

	t.Run("should credit only the satellite data for the satellite style", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026",
			request(domain.BuildStyleSatellite).BaseMapAttribution(one))
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20261130 2026-11-30 (satellite)",
			request(domain.BuildStyleSatellite).BaseMapOrigin(one))
	})

	t.Run("should credit OpenStreetMap and the elevation for the map style", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "© OpenStreetMap contributors; Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus",
			request(domain.BuildStyleMap).BaseMapAttribution(nil))
		assert.Equal(t, "built by geodata build: OpenStreetMap + Copernicus DEM GLO-30 hillshade (map)",
			request(domain.BuildStyleMap).BaseMapOrigin(nil))
	})

	t.Run("should name both scenes of a mosaic in the origin", func(t *testing.T) {
		// given
		two := []domain.SatelliteScene{one[0], scene("S2B_MSIL2A_20261201", 5, buildArea)}

		// when / then
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20261130 2026-11-30, S2B_MSIL2A_20261201 2026-11-30 + OpenStreetMap (hybrid)",
			request(domain.BuildStyleHybrid).BaseMapOrigin(two))
	})

	t.Run("should credit the elevation data in the elevation origin", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "built by geodata build: Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus",
			request(domain.BuildStyleHybrid).ElevationOrigin())
	})
}

func Test_BuildWarnings(t *testing.T) {
	roads := func(count int) []domain.VectorFeature {
		features := make([]domain.VectorFeature, count)
		for i := range features {
			features[i] = domain.VectorFeature{Kind: domain.FeatureKindRoad, Class: "residential"}
		}
		return features
	}

	t.Run("should warn about a scene cloudier than a tenth", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{scene("cloudy", 15, buildArea)}

		// when
		warnings := domain.BuildWarnings(domain.BuildStyleHybrid, scenes, roads(30))

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "cloudy")
		assert.Contains(t, warnings[0], "15.0%")
	})

	t.Run("should not warn about a scene at exactly a tenth of cloud", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{scene("clear-enough", 10, buildArea)}

		// when
		warnings := domain.BuildWarnings(domain.BuildStyleHybrid, scenes, roads(30))

		// then
		assert.Empty(t, warnings)
	})

	t.Run("should warn when fewer than twenty roads were found", func(t *testing.T) {
		// given / when
		warnings := domain.BuildWarnings(domain.BuildStyleHybrid, nil, roads(3))

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "3 roads")
	})

	t.Run("should not count water or places as roads", func(t *testing.T) {
		// given
		features := append(roads(19),
			domain.VectorFeature{Kind: domain.FeatureKindWater, Class: "river"},
			domain.VectorFeature{Kind: domain.FeatureKindPlace, Class: "town", Name: "Itaquara"})

		// when
		warnings := domain.BuildWarnings(domain.BuildStyleMap, nil, features)

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "19 roads")
	})

	t.Run("should never warn about roads for the satellite style, which draws none", func(t *testing.T) {
		// given / when
		warnings := domain.BuildWarnings(domain.BuildStyleSatellite, nil, nil)

		// then
		assert.Empty(t, warnings)
	})
}

func Test_NewGeoDataSourceWithOrigin(t *testing.T) {
	t.Run("should record the origin on the source", func(t *testing.T) {
		// given
		inspected := domain.InspectedGeoData{
			Format:      domain.DataFormatMBTiles,
			Type:        domain.DataTypeBaseMap,
			BoundingBox: buildArea,
		}

		// when
		source := domain.NewGeoDataSourceWithOrigin("itaquara", "/data/itaquara.mbtiles", inspected, "built by geodata build: Sentinel-2 S2A 2026-11-30 + OpenStreetMap (hybrid)")

		// then
		assert.Equal(t, "itaquara", source.Name)
		assert.Equal(t, "/data/itaquara.mbtiles", source.Path)
		assert.Equal(t, domain.DataTypeBaseMap, source.Type)
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A 2026-11-30 + OpenStreetMap (hybrid)", source.Origin)
		assert.False(t, source.RegisteredAt.IsZero())
	})

	t.Run("should leave the origin empty for a source registered by hand", func(t *testing.T) {
		// given / when
		source := domain.NewGeoDataSource("itaquara", "/data/itaquara.mbtiles", domain.InspectedGeoData{})

		// then
		assert.Empty(t, source.Origin)
	})
}

func Test_BuildArea(t *testing.T) {
	margin := domain.BoundingBox{MinLatitude: -13.5, MaxLatitude: -13.4, MinLongitude: -40.0, MaxLongitude: -39.9}

	t.Run("should take in what the flight sees beyond the margin", func(t *testing.T) {
		// given a view reaching past the margin to the west and the north,
		// and inside it to the east and the south
		view := domain.BoundingBox{MinLatitude: -13.45, MaxLatitude: -13.3, MinLongitude: -40.1, MaxLongitude: -39.95}

		// when
		area, err := domain.BuildArea(margin, view)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.BoundingBox{MinLatitude: -13.5, MaxLatitude: -13.3, MinLongitude: -40.1, MaxLongitude: -39.9}, area)
	})

	t.Run("should keep the margin when the flight sees nothing", func(t *testing.T) {
		// when the plan has no frames, and so no area of interest
		area, err := domain.BuildArea(margin, domain.BoundingBox{})

		// then
		require.NoError(t, err)
		assert.Equal(t, margin, area)
	})

	t.Run("should refuse a view crossing the antimeridian", func(t *testing.T) {
		// given
		view := domain.BoundingBox{MinLatitude: -13.5, MaxLatitude: -13.4, MinLongitude: 179.9, MaxLongitude: -179.9, CrossesAntimeridian: true}

		// when
		_, err := domain.BuildArea(margin, view)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})
}

func Test_SelectScenes_Mosaic(t *testing.T) {
	// a 3 by 3 degree area, and scenes of one degree square: no one scene
	// and no two together cover it, only a mosaic does
	area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 3, MinLongitude: 0, MaxLongitude: 3}
	cell := func(id string, cloud float64, latitude, longitude float64) domain.SatelliteScene {
		return domain.SatelliteScene{
			ID: id, CloudCoverPercent: cloud,
			Footprint: domain.BoundingBox{MinLatitude: latitude, MaxLatitude: latitude + 1, MinLongitude: longitude, MaxLongitude: longitude + 1},
		}
	}
	grid := func(cloud float64) []domain.SatelliteScene {
		var scenes []domain.SatelliteScene
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				scenes = append(scenes, cell(fmt.Sprintf("S%d%d", row, column), cloud+float64(row*3+column), float64(row), float64(column)))
			}
		}
		return scenes
	}

	t.Run("should mosaic as many scenes as it takes to cover the area, least cloudy first", func(t *testing.T) {
		// given the nine scenes of the area, and a cloudier copy of one
		// of them that adds nothing
		scenes := append(grid(1), cell("S11-cloudy", 19, 1, 1))

		// when
		selected := domain.SelectScenes(scenes, area)

		// then
		require.Len(t, selected, 9)
		for i := 1; i < len(selected); i++ {
			assert.LessOrEqual(t, selected[i-1].CloudCoverPercent, selected[i].CloudCoverPercent)
		}
		for _, scene := range selected {
			assert.NotEqual(t, "S11-cloudy", scene.ID)
		}
	})

	t.Run("should find nothing when the scenes leave part of the area uncovered", func(t *testing.T) {
		// given every scene but the middle one
		var scenes []domain.SatelliteScene
		for _, scene := range grid(1) {
			if scene.ID != "S11" {
				scenes = append(scenes, scene)
			}
		}

		// when
		selected := domain.SelectScenes(scenes, area)

		// then
		assert.Nil(t, selected)
	})

	t.Run("should still prefer one scene, or two, when they cover the area", func(t *testing.T) {
		// given the mosaic scenes and one scene covering everything
		whole := domain.SatelliteScene{ID: "WHOLE", CloudCoverPercent: 15, Footprint: domain.BoundingBox{MinLatitude: -1, MaxLatitude: 4, MinLongitude: -1, MaxLongitude: 4}}
		scenes := append(grid(1), whole)

		// when
		selected := domain.SelectScenes(scenes, area)

		// then
		assert.Equal(t, []domain.SatelliteScene{whole}, selected)
	})
}

func Test_SelectScenes_CoverageGrid(t *testing.T) {
	t.Run("should not take a scene whose diagonal edge cuts a corner of a large area by about a kilometer", func(t *testing.T) {
		// given a 3 by 3 degree area and a scene whose outline is the area
		// grown a degree on every side, but with its south-western corner
		// cut by a diagonal edge that leaves a triangle of the area, with
		// legs of about 1 km, outside it
		area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 3, MinLongitude: 0, MaxLongitude: 3}
		cut := 1.0 / 111.32 // about 1 km in degrees
		scene := domain.SatelliteScene{
			ID: "CUT", CloudCoverPercent: 1,
			Footprint: domain.BoundingBox{MinLatitude: -1, MaxLatitude: 4, MinLongitude: -1, MaxLongitude: 4},
			// the edge from (cut+1, -1) to (-1, cut+1) is the line where
			// latitude + longitude = cut: the triangle of the area below it,
			// at the (0, 0) corner, has no imagery
			Outline: []domain.FootprintPolygon{{Outer: []domain.Coordinate{
				{Latitude: cut + 1, Longitude: -1}, {Latitude: 4, Longitude: -1}, {Latitude: 4, Longitude: 4},
				{Latitude: -1, Longitude: 4}, {Latitude: -1, Longitude: cut + 1},
			}}},
		}

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{scene}, area)

		// then
		assert.Nil(t, selected, "a gap of about a kilometer at a corner must not pass as covered")
	})
}

func Benchmark_SelectScenes_500ScenesWithoutPair(b *testing.B) {
	// 500 scenes of one degree square over a 3 by 3 degree area: no one
	// scene and no pair covers it, so the selection goes all the way to the
	// mosaic
	area := domain.BoundingBox{MinLatitude: 0, MaxLatitude: 3, MinLongitude: 0, MaxLongitude: 3}
	var scenes []domain.SatelliteScene
	for i := 0; i < 500; i++ {
		row, column := (i/3)%3, i%3
		latitude, longitude := float64(row), float64(column)
		scenes = append(scenes, domain.SatelliteScene{
			ID:                fmt.Sprintf("S%03d", i),
			CloudCoverPercent: float64(i % 20),
			Footprint:         domain.BoundingBox{MinLatitude: latitude, MaxLatitude: latitude + 1, MinLongitude: longitude, MaxLongitude: longitude + 1},
			Outline: []domain.FootprintPolygon{{Outer: []domain.Coordinate{
				{Latitude: latitude, Longitude: longitude}, {Latitude: latitude + 1, Longitude: longitude},
				{Latitude: latitude + 1, Longitude: longitude + 1}, {Latitude: latitude, Longitude: longitude + 1},
			}}},
		})
	}
	b.ResetTimer()
	for range b.N {
		if selected := domain.SelectScenes(scenes, area); len(selected) == 0 {
			b.Fatal("the mosaic should cover the area")
		}
	}
}

func Test_GeoDataBuildRequest_Surroundings(t *testing.T) {
	request := func(style domain.BuildStyle, force bool) domain.GeoDataBuildRequest {
		built, err := domain.NewGeoDataBuildRequest("itaquara", style, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, force)
		require.NoError(t, err)
		return built
	}
	date := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	scenes := []domain.SatelliteScene{{ID: "S2A_X", Date: date}}

	t.Run("should name, credit and trace the surroundings map", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "itaquara-surroundings", request(domain.BuildStyleHybrid, false).SurroundingsName())
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026", request(domain.BuildStyleHybrid, false).SurroundingsAttribution(scenes))
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_X 2026-11-30 (hybrid surroundings)", request(domain.BuildStyleHybrid, false).SurroundingsOrigin(scenes))
		assert.Equal(t, "Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus", request(domain.BuildStyleMap, false).SurroundingsAttribution(nil))
		assert.Equal(t, "built by geodata build: Copernicus DEM GLO-30 hillshade (map surroundings)", request(domain.BuildStyleMap, false).SurroundingsOrigin(nil))
	})

	t.Run("should refuse a surroundings name already registered unless forced", func(t *testing.T) {
		// given
		registered := []domain.GeoDataSource{{Name: "itaquara-surroundings"}}

		// when / then
		assert.ErrorIs(t, request(domain.BuildStyleHybrid, false).EnsureSurroundingsNameFree(registered), domain.ErrDataSourceNameAlreadyUsed)
		assert.NoError(t, request(domain.BuildStyleHybrid, true).EnsureSurroundingsNameFree(registered))
		assert.NoError(t, request(domain.BuildStyleHybrid, false).EnsureSurroundingsNameFree(nil))
	})

	t.Run("should sum a mosaic up in the origin instead of naming every scene", func(t *testing.T) {
		// given
		mosaic := []domain.SatelliteScene{
			{ID: "A", Date: date}, {ID: "B", Date: date.AddDate(0, -5, 0)}, {ID: "C", Date: date.AddDate(0, 1, 0)},
		}

		// when / then
		assert.Equal(t, "built by geodata build: Sentinel-2 mosaic of 3 scenes, 2026-06-30 to 2026-12-30 (satellite)",
			request(domain.BuildStyleSatellite, false).BaseMapOrigin(mosaic))
		assert.Equal(t, "mosaic of 3 scenes, 2026-06-30 to 2026-12-30", domain.SceneListing(mosaic))
		assert.Equal(t, "A", domain.SceneListing(mosaic[:1]))
	})
}

func Test_SceneWarnings(t *testing.T) {
	date := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	t.Run("should gather the cloudy scenes of a mosaic in one warning", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{
			{ID: "A", Date: date, CloudCoverPercent: 12}, {ID: "B", Date: date, CloudCoverPercent: 18}, {ID: "C", Date: date, CloudCoverPercent: 2},
		}

		// when
		warnings := domain.SceneWarnings(scenes)

		// then
		require.Len(t, warnings, 1)
		assert.Equal(t, "2 of the 3 scenes have more than 10% cloud cover, up to 18.0%", warnings[0])
	})

	t.Run("should warn when the scenes of a mosaic are months apart", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{{ID: "A", Date: date}, {ID: "B", Date: date.AddDate(0, -4, 0)}}

		// when
		warnings := domain.SceneWarnings(scenes)

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "2026-07-30 to 2026-11-30")
		assert.Contains(t, warnings[0], "seams between seasons")
	})

	t.Run("should not warn about scenes weeks apart", func(t *testing.T) {
		// given
		scenes := []domain.SatelliteScene{{ID: "A", Date: date}, {ID: "B", Date: date.AddDate(0, 0, -30)}}

		// when / then
		assert.Empty(t, domain.SceneWarnings(scenes))
	})
}

func Test_TransferProgress(t *testing.T) {
	t.Run("should say how much is done, how fast and how long is left", func(t *testing.T) {
		// given
		transfer := domain.TransferProgress{Done: 25, Total: 100, Elapsed: 5 * time.Second}

		// when
		fraction, known := transfer.Fraction()
		remaining, estimated := transfer.Remaining()

		// then
		assert.True(t, known)
		assert.Equal(t, 0.25, fraction)
		assert.Equal(t, 5.0, transfer.BytesPerSecond())
		assert.True(t, estimated)
		assert.Equal(t, 15*time.Second, remaining)
	})

	t.Run("should not count what a resumed download already had towards its speed", func(t *testing.T) {
		// given
		transfer := domain.TransferProgress{Done: 60, Total: 100, Elapsed: 2 * time.Second, Resumed: 50}

		// when
		remaining, _ := transfer.Remaining()

		// then
		assert.Equal(t, 5.0, transfer.BytesPerSecond())
		assert.Equal(t, 8*time.Second, remaining)
	})

	t.Run("should not tell the share or the time left of a transfer of unknown size", func(t *testing.T) {
		// given
		transfer := domain.TransferProgress{Done: 25, Elapsed: time.Second}

		// when
		_, known := transfer.Fraction()
		_, estimated := transfer.Remaining()

		// then
		assert.False(t, known)
		assert.False(t, estimated)
	})

	t.Run("should not tell the speed or the time left before any time has passed", func(t *testing.T) {
		// given
		transfer := domain.TransferProgress{Done: 0, Total: 100}

		// when
		_, estimated := transfer.Remaining()

		// then
		assert.Zero(t, transfer.BytesPerSecond())
		assert.False(t, estimated)
	})
}

func Test_NewGeoDataBuildRequest_Imagery(t *testing.T) {
	t.Run("should build a CBERS request for the hybrid style", func(t *testing.T) {
		// given / when
		request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.ImageryCBERS, request.Imagery)
	})

	t.Run("should refuse an unknown imagery source", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySource("landsat"), 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "sentinel")
		assert.ErrorContains(t, err, "cbers")
	})

	t.Run("should refuse CBERS for the map style, which uses no imagery", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleMap, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "map style")
	})

	t.Run("should refuse CBERS when only the elevation is built", func(t *testing.T) {
		// given / when
		_, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetElevation, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "only the elevation")
	})
}

func Test_GeoDataBuildRequest_CBERSAttributionAndOrigin(t *testing.T) {
	request, err := domain.NewGeoDataBuildRequest("itaquara", domain.BuildStyleHybrid, domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImageryCBERS, 6000, 20, false)
	require.NoError(t, err)
	cbers := []domain.SatelliteScene{{
		ID: "CBERS4A_WPM_PCA_RGB321_20261108_197_130", Imagery: domain.ImageryCBERS,
		Date:              time.Date(2026, time.November, 8, 0, 0, 0, 0, time.UTC),
		CloudCoverPercent: 0, CloudCoverEstimated: true, Footprint: buildArea,
	}}
	sentinel := []domain.SatelliteScene{scene("S2A_MSIL2A_20260822", 0.1, buildArea)}

	t.Run("should credit INPE and OpenStreetMap for a CBERS detail map", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "Imagem CBERS-4A/WPM © INPE (CC BY 4.0); © OpenStreetMap contributors",
			request.BaseMapAttribution(cbers))
		assert.Equal(t, "built by geodata build: CBERS-4A CBERS4A_WPM_PCA_RGB321_20261108_197_130 2026-11-08 + OpenStreetMap (hybrid)",
			request.BaseMapOrigin(cbers))
	})

	t.Run("should tell the truth in attribution and origin when CBERS fell back to Sentinel-2", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026; © OpenStreetMap contributors",
			request.BaseMapAttribution(sentinel))
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20260822 2026-11-30 + OpenStreetMap (hybrid); CBERS-4A was asked for, but no usable scene covered the detail area",
			request.BaseMapOrigin(sentinel))
	})

	t.Run("should credit the surroundings by its own scenes", func(t *testing.T) {
		// given / when / then
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026",
			request.SurroundingsAttribution(sentinel))
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20260822 2026-11-30 (hybrid surroundings)",
			request.SurroundingsOrigin(sentinel))
	})
}

func Test_CBersArchiveCovers(t *testing.T) {
	t.Run("should cover an area in South America", func(t *testing.T) {
		// given
		itaquara := domain.BoundingBox{MinLatitude: -13.54, MaxLatitude: -13.39, MinLongitude: -40.0, MaxLongitude: -39.85}

		// when / then
		assert.True(t, domain.CBERSArchiveCovers(itaquara))
	})

	t.Run("should not cover an area in Europe", func(t *testing.T) {
		// given
		lisbon := domain.BoundingBox{MinLatitude: 38.6, MaxLatitude: 38.8, MinLongitude: -9.3, MaxLongitude: -9.0}

		// when / then
		assert.False(t, domain.CBERSArchiveCovers(lisbon))
	})

	t.Run("should ask about an area partly inside the coverage", func(t *testing.T) {
		// given
		edge := domain.BoundingBox{MinLatitude: 5, MaxLatitude: 8, MinLongitude: -60, MaxLongitude: -58}

		// when / then
		assert.True(t, domain.CBERSArchiveCovers(edge))
	})
}

func Test_ImageryWarnings(t *testing.T) {
	now := time.Date(2026, time.December, 26, 0, 0, 0, 0, time.UTC)
	cbersScene := func(date time.Time) []domain.SatelliteScene {
		return []domain.SatelliteScene{{
			ID: "CBERS4A_WPM_PCA_RGB321_197_130", Imagery: domain.ImageryCBERS,
			Date: date, CloudCoverEstimated: true, Footprint: buildArea,
		}}
	}
	sentinel := []domain.SatelliteScene{scene("S2A_MSIL2A_20260822", 0.1, buildArea)}

	t.Run("should warn that detail and surroundings come from different sources", func(t *testing.T) {
		// given / when
		warnings := domain.ImageryWarnings(cbersScene(time.Date(2026, time.November, 8, 0, 0, 0, 0, time.UTC)), sentinel, now)

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "CBERS-4A")
		assert.Contains(t, warnings[0], "Sentinel-2")
		assert.Contains(t, warnings[0], "colors may differ")
	})

	t.Run("should warn about a CBERS scene older than a year", func(t *testing.T) {
		// given / when
		warnings := domain.ImageryWarnings(cbersScene(time.Date(2023, time.April, 16, 0, 0, 0, 0, time.UTC)), nil, now)

		// then
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "2023-04-16")
		assert.Contains(t, warnings[0], "over a year old")
	})

	t.Run("should stay silent for a recent Sentinel-2 detail and surroundings", func(t *testing.T) {
		// given / when / then
		assert.Empty(t, domain.ImageryWarnings(sentinel, sentinel, now))
	})

	t.Run("should name the fallback and its reason", func(t *testing.T) {
		// given / when
		warning := domain.ImageryFallbackWarning(domain.ImageryFallbackOutsideCoverage)

		// then
		assert.Contains(t, warning, "South America")
		assert.Contains(t, warning, "Sentinel-2")
	})
}

func Test_SelectScenes_EqualCloudPrefersRecent(t *testing.T) {
	t.Run("should prefer the most recent scene when estimated cloud ties", func(t *testing.T) {
		// given
		older := scene("older", 0, buildArea)
		older.Date = time.Date(2023, time.April, 16, 0, 0, 0, 0, time.UTC)
		newer := scene("newer", 0, buildArea)
		newer.Date = time.Date(2026, time.November, 8, 0, 0, 0, 0, time.UTC)

		// when
		selected := domain.SelectScenes([]domain.SatelliteScene{older, newer}, buildArea)

		// then
		require.Len(t, selected, 1)
		assert.Equal(t, "newer", selected[0].ID)
	})
}
