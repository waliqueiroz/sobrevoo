package application_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/application/mockapplication"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/builddomain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/mockdomain"
)

func Test_geoDataService_Register(t *testing.T) {
	t.Run("should reject a name already used by another registered source", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("europa-central-mapa").Return(domain.GeoDataSource{Name: "europa-central-mapa"}, true, nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Register("europa-central-mapa", "/data/mapa.mbtiles")

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNameAlreadyUsed)
	})

	t.Run("should propagate the repository's FindByName error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName(gomock.Any()).Return(domain.GeoDataSource{}, false, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Register("x", "/data/mapa.mbtiles")

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should propagate the inspector's error unchanged when the name is not yet used", func(t *testing.T) {
		// given
		wantErr := domain.ErrUnsupportedDataFormat

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("europa-central-mapa").Return(domain.GeoDataSource{}, false, nil)

		inspector := mockdomain.NewMockGeoDataInspector(mockCtrl)
		inspector.EXPECT().Inspect("/data/mapa.mbtiles").Return(domain.InspectedGeoData{}, wantErr)

		service := application.NewGeoDataService(repository, inspector, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Register("europa-central-mapa", "/data/mapa.mbtiles")

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should save and return the source built from what the inspector discovered", func(t *testing.T) {
		// given: NewGeoDataSource's own construction rules (fields, RegisteredAt)
		// are covered in internal/domain/geo_data_source_test.go — this only
		// checks the service wires the inspector's result into the repository.
		inspected := domain.InspectedGeoData{
			Format:      domain.DataFormatMBTiles,
			Type:        domain.DataTypeBaseMap,
			BoundingBox: domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20},
		}

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("europa-central-mapa").Return(domain.GeoDataSource{}, false, nil)

		inspector := mockdomain.NewMockGeoDataInspector(mockCtrl)
		inspector.EXPECT().Inspect("/data/mapa.mbtiles").Return(inspected, nil)

		var saved domain.GeoDataSource
		repository.EXPECT().Save(gomock.Any()).DoAndReturn(func(source domain.GeoDataSource) error {
			saved = source
			return nil
		})

		service := application.NewGeoDataService(repository, inspector, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		source, err := service.Register("europa-central-mapa", "/data/mapa.mbtiles")

		// then
		require.NoError(t, err)
		assert.Equal(t, "europa-central-mapa", source.Name)
		assert.Equal(t, "/data/mapa.mbtiles", source.Path)
		assert.Equal(t, inspected.Type, source.Type)
		assert.Equal(t, inspected.Format, source.Format)
		assert.Equal(t, inspected.BoundingBox, source.BoundingBox)
		assert.Equal(t, source, saved)
	})

	t.Run("should propagate the repository's Save error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName(gomock.Any()).Return(domain.GeoDataSource{}, false, nil)
		repository.EXPECT().Save(gomock.Any()).Return(wantErr)

		inspector := mockdomain.NewMockGeoDataInspector(mockCtrl)
		inspector.EXPECT().Inspect(gomock.Any()).Return(domain.InspectedGeoData{}, nil)

		service := application.NewGeoDataService(repository, inspector, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Register("europa-central-mapa", "/data/mapa.mbtiles")

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}

func Test_geoDataService_List(t *testing.T) {
	t.Run("should propagate the repository's error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.List()

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should return an empty list when no source is registered", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		summaries, err := service.List()

		// then
		require.NoError(t, err)
		assert.Empty(t, summaries)
	})

	t.Run("should mark each source's availability using the file checker, leaving the others unaffected", func(t *testing.T) {
		// given
		present := domain.GeoDataSource{Name: "europa-mapa", Path: "/data/mapa.mbtiles"}
		missing := domain.GeoDataSource{Name: "europa-relevo", Path: "/data/relevo.tif"}

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{present, missing}, nil)

		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists("/data/mapa.mbtiles").Return(true)
		fileChecker.EXPECT().Exists("/data/relevo.tif").Return(false)

		service := application.NewGeoDataService(repository, nil, fileChecker, nil, nil, application.GeoDataBuildDependencies{})

		// when
		summaries, err := service.List()

		// then
		require.NoError(t, err)
		require.Len(t, summaries, 2)
		assert.Equal(t, present, summaries[0].Source)
		assert.True(t, summaries[0].Available)
		assert.Equal(t, missing, summaries[1].Source)
		assert.False(t, summaries[1].Available)
	})
}

func Test_geoDataService_Remove(t *testing.T) {
	t.Run("should reject a name that does not match any registered source", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("nao-existe").Return(domain.GeoDataSource{}, false, nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Remove("nao-existe", false)

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNotRegistered)
	})

	t.Run("should propagate the repository's FindByName error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName(gomock.Any()).Return(domain.GeoDataSource{}, false, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Remove("x", false)

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should delete the registered source with the given name", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("europa-mapa").Return(domain.GeoDataSource{Name: "europa-mapa"}, true, nil)
		repository.EXPECT().Delete("europa-mapa").Return(nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		removal, err := service.Remove("europa-mapa", false)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.SourceRemoval{Source: domain.GeoDataSource{Name: "europa-mapa"}}, removal)
	})

	t.Run("should propagate the repository's Delete error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().FindByName("europa-mapa").Return(domain.GeoDataSource{Name: "europa-mapa"}, true, nil)
		repository.EXPECT().Delete("europa-mapa").Return(wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Remove("europa-mapa", false)

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}

func Test_geoDataService_RemoveDeletingFiles(t *testing.T) {
	built := domain.GeoDataSource{Name: "itaquara", Path: "/home/wali/.sobrevoo/data/itaquara.mbtiles"}
	dependencies := func(remover domain.FileRemover) application.GeoDataBuildDependencies {
		return application.GeoDataBuildDependencies{DataDirectory: "/home/wali/.sobrevoo/data", FileRemover: remover}
	}

	t.Run("should delete the file of a source built inside the data directory", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("itaquara").Return(built, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built}, nil)
		gomock.InOrder(
			repository.EXPECT().Delete("itaquara").Return(nil),
			fileChecker.EXPECT().Exists(built.Path).Return(true),
			remover.EXPECT().Remove(built.Path).Return(nil),
		)
		service := application.NewGeoDataService(repository, nil, fileChecker, nil, nil, dependencies(remover))

		// when
		removal, err := service.Remove("itaquara", true)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.SourceRemoval{Source: built, FileDeleted: true}, removal)
	})

	t.Run("should keep a file registered from outside the data directory, saying why", func(t *testing.T) {
		// given
		mine := domain.GeoDataSource{Name: "meu-mapa", Path: "/home/wali/mapas/meu.mbtiles"}
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("meu-mapa").Return(mine, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{mine}, nil)
		repository.EXPECT().Delete("meu-mapa").Return(nil)
		remover.EXPECT().Remove(gomock.Any()).Times(0)
		service := application.NewGeoDataService(repository, nil, nil, nil, nil, dependencies(remover))

		// when
		removal, err := service.Remove("meu-mapa", true)

		// then
		require.NoError(t, err)
		assert.False(t, removal.FileDeleted)
		assert.Equal(t, domain.FileKeptOutsideDataDirectory, removal.FileKept)
	})

	t.Run("should keep a file another registered source still uses", func(t *testing.T) {
		// given
		alias := domain.GeoDataSource{Name: "outro-nome", Path: built.Path}
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("itaquara").Return(built, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built, alias}, nil)
		repository.EXPECT().Delete("itaquara").Return(nil)
		remover.EXPECT().Remove(gomock.Any()).Times(0)
		service := application.NewGeoDataService(repository, nil, nil, nil, nil, dependencies(remover))

		// when
		removal, err := service.Remove("itaquara", true)

		// then
		require.NoError(t, err)
		assert.False(t, removal.FileDeleted)
		assert.Equal(t, `it is still registered as "outro-nome"`, removal.FileKept)
	})

	t.Run("should say a file was already missing instead of deleting it", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("itaquara").Return(built, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built}, nil)
		repository.EXPECT().Delete("itaquara").Return(nil)
		fileChecker.EXPECT().Exists(built.Path).Return(false)
		remover.EXPECT().Remove(gomock.Any()).Times(0)
		service := application.NewGeoDataService(repository, nil, fileChecker, nil, nil, dependencies(remover))

		// when
		removal, err := service.Remove("itaquara", true)

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.FileKeptMissing, removal.FileKept)
	})

	t.Run("should say the entry was removed when the file could not be deleted", func(t *testing.T) {
		// given
		wantErr := errors.New("permission denied")
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("itaquara").Return(built, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built}, nil)
		repository.EXPECT().Delete("itaquara").Return(nil)
		fileChecker.EXPECT().Exists(built.Path).Return(true)
		remover.EXPECT().Remove(built.Path).Return(wantErr)
		service := application.NewGeoDataService(repository, nil, fileChecker, nil, nil, dependencies(remover))

		// when
		_, err := service.Remove("itaquara", true)

		// then
		assert.ErrorIs(t, err, wantErr)
		assert.ErrorContains(t, err, `removed "itaquara" from the registry, but could not delete its file`)
	})

	t.Run("should never delete a file when the registry entry could not be removed", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().FindByName("itaquara").Return(built, true, nil)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built}, nil)
		repository.EXPECT().Delete("itaquara").Return(wantErr)
		remover.EXPECT().Remove(gomock.Any()).Times(0)
		service := application.NewGeoDataService(repository, nil, nil, nil, nil, dependencies(remover))

		// when
		_, err := service.Remove("itaquara", true)

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}

func Test_geoDataService_ClearDeletingFiles(t *testing.T) {
	t.Run("should delete the files built inside the data directory and keep the others, once each", func(t *testing.T) {
		// given
		built := domain.GeoDataSource{Name: "itaquara", Path: "/home/wali/.sobrevoo/data/itaquara.mbtiles"}
		alias := domain.GeoDataSource{Name: "de-novo", Path: built.Path}
		mine := domain.GeoDataSource{Name: "meu-mapa", Path: "/home/wali/mapas/meu.mbtiles"}
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		remover := mockdomain.NewMockFileRemover(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{built, alias, mine}, nil)
		repository.EXPECT().Clear().Return(nil)
		gomock.InOrder(
			fileChecker.EXPECT().Exists(built.Path).Return(true),
			remover.EXPECT().Remove(built.Path).Return(nil),
			fileChecker.EXPECT().Exists(built.Path).Return(false),
		)
		service := application.NewGeoDataService(repository, nil, fileChecker, nil, nil,
			application.GeoDataBuildDependencies{DataDirectory: "/home/wali/.sobrevoo/data", FileRemover: remover})

		// when
		removals, err := service.Clear(true, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, []domain.SourceRemoval{
			{Source: built, FileDeleted: true},
			{Source: alias, FileKept: domain.FileKeptMissing},
			{Source: mine, FileKept: domain.FileKeptOutsideDataDirectory},
		}, removals)
	})
}

func Test_geoDataService_Clear(t *testing.T) {
	t.Run("should refuse without removing anything when not confirmed, reporting how many entries would be removed", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{
			builddomain.NewGeoDataSourceBuilder().WithName("a").Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("b").Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("c").Build(),
		}, nil)
		repository.EXPECT().Clear().Times(0)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		removed, err := service.Clear(false, false)

		// then
		assert.ErrorIs(t, err, domain.ErrRegistryClearNotConfirmed)
		assert.ErrorContains(t, err, "3 entries would be removed")
		assert.Empty(t, removed)
	})

	t.Run("should remove every registered source when confirmed", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{
			builddomain.NewGeoDataSourceBuilder().WithName("a").Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("b").Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("c").Build(),
		}, nil)
		repository.EXPECT().Clear().Return(nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		removed, err := service.Clear(true, false)

		// then
		require.NoError(t, err)
		assert.Len(t, removed, 3)
		assert.False(t, removed[0].FileDeleted)
		assert.Empty(t, removed[0].FileKept)
	})

	t.Run("should accept an already empty registry without error when confirmed", func(t *testing.T) {
		// given
		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, nil)
		repository.EXPECT().Clear().Return(nil)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		removed, err := service.Clear(true, false)

		// then
		require.NoError(t, err)
		assert.Empty(t, removed)
	})

	t.Run("should propagate the repository's List error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Clear(true, false)

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should propagate the repository's Clear error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{builddomain.NewGeoDataSourceBuilder().Build()}, nil)
		repository.EXPECT().Clear().Return(wantErr)

		service := application.NewGeoDataService(repository, nil, nil, nil, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.Clear(true, false)

		// then
		assert.ErrorIs(t, err, wantErr)
	})
}

func Test_geoDataService_CheckCoverage(t *testing.T) {
	t.Run("should propagate TrackService.Clean's error unchanged", func(t *testing.T) {
		// given
		wantErr := domain.ErrEmptyFile

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, nil)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{}, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, trackService, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{})

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should resolve the selection before cleaning the track, never calling TrackService when the requested name is invalid", func(t *testing.T) {
		// given
		baseMap := builddomain.NewGeoDataSourceBuilder().WithName("mapa-a").WithType(domain.DataTypeBaseMap).Build()

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{baseMap}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Times(0)

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})
		name := "nao-existe"

		// when
		_, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{BaseMapName: &name})

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNotRegistered)
	})

	t.Run("should exclude an unavailable source's file from being resolved by name, treating it as not registered", func(t *testing.T) {
		// given
		baseMap := builddomain.NewGeoDataSourceBuilder().WithName("mapa-a").WithType(domain.DataTypeBaseMap).WithPath("/data/mapa.mbtiles").Build()

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{baseMap}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists("/data/mapa.mbtiles").Return(false)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Times(0)

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})
		name := "mapa-a"

		// when
		_, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{BaseMapName: &name})

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNotRegistered)
	})

	t.Run("should use exclusively the requested source of each type when a selection is given", func(t *testing.T) {
		// given
		mapaA := builddomain.NewGeoDataSourceBuilder().WithName("mapa-a").WithType(domain.DataTypeBaseMap).Build()
		mapaB := builddomain.NewGeoDataSourceBuilder().WithName("mapa-b").WithType(domain.DataTypeBaseMap).Build()
		elevation := builddomain.NewGeoDataSourceBuilder().WithName("europa-relevo").WithType(domain.DataTypeElevation).Build()

		mockCtrl := gomock.NewController(t)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{mapaA, mapaB, elevation}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Return(cleanedCoverageTrack(), nil)

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})
		name := "mapa-b"

		// when
		report, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{BaseMapName: &name})

		// then
		require.NoError(t, err)
		require.Len(t, report.BaseMapSourcesUsed, 1)
		assert.Equal(t, "mapa-b", report.BaseMapSourcesUsed[0].Name)
	})

	t.Run("should propagate the repository's List error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")

		mockCtrl := gomock.NewController(t)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Times(0)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return(nil, wantErr)

		service := application.NewGeoDataService(repository, nil, nil, trackService, nil, application.GeoDataBuildDependencies{})

		// when
		_, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{})

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should hand the cleaned route and the registered sources to domain.ComputeCoverage", func(t *testing.T) {
		// given: ComputeCoverage's own coverage rules (winner selection,
		// segments, status) are covered in
		// internal/domain/geo_data_coverage_test.go — this only checks the
		// service asks TrackService for the cleaned (not simplified) track
		// — research.md item 9 — and calls through with what the repository
		// reports.
		baseMap := builddomain.NewGeoDataSourceBuilder().WithName("europa-mapa").WithType(domain.DataTypeBaseMap).Build()
		elevation := builddomain.NewGeoDataSourceBuilder().WithName("europa-relevo").WithType(domain.DataTypeElevation).Build()

		mockCtrl := gomock.NewController(t)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Return(cleanedCoverageTrack(), nil)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{baseMap, elevation}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})

		// when
		report, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{})

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.CoverageStatusFull, report.Status)
	})

	t.Run("should exclude a registered source whose file no longer exists before checking coverage", func(t *testing.T) {
		// given
		baseMap := builddomain.NewGeoDataSourceBuilder().WithName("europa-mapa").WithType(domain.DataTypeBaseMap).WithPath("/data/mapa.mbtiles").Build()
		elevation := builddomain.NewGeoDataSourceBuilder().WithName("europa-relevo").WithType(domain.DataTypeElevation).WithPath("/data/relevo.tif").Build()

		mockCtrl := gomock.NewController(t)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Return(cleanedCoverageTrack(), nil)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{baseMap, elevation}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists("/data/mapa.mbtiles").Return(false)
		fileChecker.EXPECT().Exists("/data/relevo.tif").Return(true)

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})

		// when
		report, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{})

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.CoverageStatusPartial, report.Status)
		require.Len(t, report.UncoveredSegments, 1)
		assert.Equal(t, domain.MissingBaseMap, report.UncoveredSegments[0].Missing)
		assert.Empty(t, report.BaseMapSourcesUsed)
	})

	t.Run("should report the gap, without mixing in another registered source, for an explicitly requested base map that covers only part of the track", func(t *testing.T) {
		// given: "partial" covers only the first point (45,15); "whole-track"
		// would cover both, but is never requested
		partial := builddomain.NewGeoDataSourceBuilder().WithName("partial").WithType(domain.DataTypeBaseMap).
			WithBoundingBox(domain.BoundingBox{MinLatitude: 44, MaxLatitude: 45.5, MinLongitude: 14, MaxLongitude: 15.5}).Build()
		wholeTrack := builddomain.NewGeoDataSourceBuilder().WithName("whole-track").WithType(domain.DataTypeBaseMap).
			WithBoundingBox(domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20}).Build()
		elevation := builddomain.NewGeoDataSourceBuilder().WithName("europa-relevo").WithType(domain.DataTypeElevation).
			WithBoundingBox(domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20}).Build()

		mockCtrl := gomock.NewController(t)
		trackService := mockapplication.NewMockTrackService(mockCtrl)
		trackService.EXPECT().Clean(gomock.Any()).Return(cleanedCoverageTrack(), nil)
		repository := mockdomain.NewMockGeoDataRepository(mockCtrl)
		repository.EXPECT().List().Return([]domain.GeoDataSource{partial, wholeTrack, elevation}, nil)
		fileChecker := mockdomain.NewMockFileChecker(mockCtrl)
		fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()

		service := application.NewGeoDataService(repository, nil, fileChecker, trackService, nil, application.GeoDataBuildDependencies{})
		name := "partial"

		// when
		report, err := service.CheckCoverage(strings.NewReader(""), domain.SourceSelection{BaseMapName: &name})

		// then
		require.NoError(t, err)
		assert.Equal(t, domain.CoverageStatusPartial, report.Status)
		require.Len(t, report.UncoveredSegments, 1)
		assert.Equal(t, domain.MissingBaseMap, report.UncoveredSegments[0].Missing)
		require.Len(t, report.BaseMapSourcesUsed, 1)
		assert.Equal(t, "partial", report.BaseMapSourcesUsed[0].Name)
	})
}

// cleanedCoverageTrack is a short cleaned track around (45,15)-(46,16),
// shared by the CheckCoverage scenarios.
func cleanedCoverageTrack() domain.CleanedTrack {
	points := []domain.TrackPoint{
		builddomain.NewTrackPointBuilder().WithLatitude(45).WithLongitude(15).Build(),
		builddomain.NewTrackPointBuilder().WithLatitude(46).WithLongitude(16).Build(),
	}
	return domain.CleanedTrack{Track: builddomain.NewTrackBuilder().WithPoints(points...).Build(), Route: domain.Route{Points: points}}
}

// reliefWorld is the area a relief in these tests covers.
var reliefWorld = domain.BoundingBox{MinLatitude: 40, MaxLatitude: 41, MinLongitude: 10, MaxLongitude: 11}

// an 8 × 8 grid of 0.125° cells over reliefWorld, exactly representable
var reliefWorldInfo = domain.ElevationGridInfo{
	Rows: 8, Cols: 8,
	NorthLatitude: 41, WestLongitude: 10,
	CellLatitude: 0.125, CellLongitude: 0.125,
	UnitToMeters: 1,
}

func Test_geoDataService_ElevationAt(t *testing.T) {
	type mocks struct {
		repository  *mockdomain.MockGeoDataRepository
		fileChecker *mockdomain.MockFileChecker
		reader      *mockdomain.MockElevationReader
		service     application.GeoDataService
	}
	newMocks := func(t *testing.T) mocks {
		mockCtrl := gomock.NewController(t)
		m := mocks{
			repository:  mockdomain.NewMockGeoDataRepository(mockCtrl),
			fileChecker: mockdomain.NewMockFileChecker(mockCtrl),
			reader:      mockdomain.NewMockElevationReader(mockCtrl),
		}
		m.service = application.NewGeoDataService(m.repository, nil, m.fileChecker, nil, m.reader, application.GeoDataBuildDependencies{})
		return m
	}
	relief := func(name string, area domain.BoundingBox) domain.GeoDataSource {
		return builddomain.NewGeoDataSourceBuilder().WithName(name).WithPath("/data/" + name + ".tif").
			WithType(domain.DataTypeElevation).WithFormat(domain.DataFormatGeoTIFF).WithBoundingBox(area).Build()
	}

	t.Run("should read the cell that contains the point, in meters, and say which source and cell it is", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(dem.Path).Return(true)
		m.reader.EXPECT().Describe(dem.Path).Return(reliefWorldInfo, nil)
		m.reader.EXPECT().ReadWindow(dem.Path, domain.GridWindow{FirstRow: 3, FirstCol: 2, Rows: 1, Cols: 1}).
			Return(domain.ElevationWindow{Values: []float32{760}}, nil)

		// when
		reading, err := m.service.ElevationAt(40.55, 10.35)

		// then
		require.NoError(t, err)
		assert.True(t, reading.HasValue)
		assert.Equal(t, 760.0, reading.Meters)
		assert.Equal(t, "dem", reading.Source.Name)
		assert.Equal(t, 3, reading.Row)
		assert.Equal(t, 2, reading.Col)
		assert.Equal(t, 40.55, reading.Latitude)
		assert.Equal(t, 10.35, reading.Longitude)
	})

	t.Run("should say the file has no value for the cell, rather than fail or give zero", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)
		m.reader.EXPECT().Describe(gomock.Any()).Return(reliefWorldInfo, nil)
		m.reader.EXPECT().ReadWindow(gomock.Any(), gomock.Any()).
			Return(domain.ElevationWindow{Values: []float32{float32(math.NaN())}}, nil)

		// when
		reading, err := m.service.ElevationAt(40.55, 10.35)

		// then
		require.NoError(t, err)
		assert.False(t, reading.HasValue)
		assert.Equal(t, 0.0, reading.Meters)
	})

	t.Run("should pick the smaller of two reliefs that cover the point", func(t *testing.T) {
		// given
		m := newMocks(t)
		big := relief("big", domain.BoundingBox{MinLatitude: 30, MaxLatitude: 50, MinLongitude: 0, MaxLongitude: 20})
		small := relief("small", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{big, small}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		m.reader.EXPECT().Describe(small.Path).Return(reliefWorldInfo, nil)
		m.reader.EXPECT().ReadWindow(small.Path, gomock.Any()).Return(domain.ElevationWindow{Values: []float32{5}}, nil)

		// when
		reading, err := m.service.ElevationAt(40.55, 10.35)

		// then
		require.NoError(t, err)
		assert.Equal(t, "small", reading.Source.Name)
	})

	t.Run("should ignore a relief whose file is no longer there", func(t *testing.T) {
		// given
		m := newMocks(t)
		gone := relief("gone", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{gone}, nil)
		m.fileChecker.EXPECT().Exists(gone.Path).Return(false)

		// when
		_, err := m.service.ElevationAt(40.55, 10.35)

		// then
		assert.ErrorIs(t, err, domain.ErrElevationNotCovered)
	})

	t.Run("should not consider base maps", func(t *testing.T) {
		// given
		m := newMocks(t)
		baseMap := builddomain.NewGeoDataSourceBuilder().WithType(domain.DataTypeBaseMap).WithBoundingBox(reliefWorld).Build()
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{baseMap}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)

		// when
		_, err := m.service.ElevationAt(40.55, 10.35)

		// then
		assert.ErrorIs(t, err, domain.ErrElevationNotCovered)
	})

	t.Run("should say that no relief covers a point outside every relief", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)

		// when
		_, err := m.service.ElevationAt(0, 0)

		// then
		assert.ErrorIs(t, err, domain.ErrElevationNotCovered)
	})

	t.Run("should refuse a coordinate out of range without looking at the registry", func(t *testing.T) {
		// given: mocks with no expectations fail the test if they are called
		m := newMocks(t)

		// when
		_, err := m.service.ElevationAt(91, 0)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidCoordinate)
	})

	t.Run("should give the same answer for longitude 180 and -180", func(t *testing.T) {
		// given
		crossing := relief("crossing", domain.BoundingBox{MinLatitude: -1, MaxLatitude: 1, MinLongitude: 170, MaxLongitude: -170, CrossesAntimeridian: true})
		info := domain.ElevationGridInfo{Rows: 8, Cols: 160, NorthLatitude: 1, WestLongitude: 170, CellLatitude: 0.25, CellLongitude: 0.125, UnitToMeters: 1}
		m := newMocks(t)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{crossing}, nil).Times(2)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true).Times(2)
		m.reader.EXPECT().Describe(gomock.Any()).Return(info, nil).Times(2)
		m.reader.EXPECT().ReadWindow(gomock.Any(), gomock.Any()).Return(domain.ElevationWindow{Values: []float32{42}}, nil).Times(2)

		// when
		east, eastErr := m.service.ElevationAt(0.3, 180)
		west, westErr := m.service.ElevationAt(0.3, -180)

		// then
		require.NoError(t, eastErr)
		require.NoError(t, westErr)
		assert.Equal(t, east.Row, west.Row)
		assert.Equal(t, east.Col, west.Col)
		assert.Equal(t, east.Meters, west.Meters)
		assert.Equal(t, -180.0, east.Longitude)
	})

	t.Run("should read the same cell a slice would, so the values agree", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)
		m.reader.EXPECT().Describe(gomock.Any()).Return(reliefWorldInfo, nil)
		var asked domain.GridWindow
		m.reader.EXPECT().ReadWindow(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ string, w domain.GridWindow) (domain.ElevationWindow, error) {
				asked = w
				return domain.ElevationWindow{Values: []float32{321}}, nil
			})

		// when
		reading, err := m.service.ElevationAt(40.55, 10.35)

		// then: the cell a slice of a region holding the point would give for it
		require.NoError(t, err)
		area := domain.BoundingBox{MinLatitude: 40.2, MaxLatitude: 40.9, MinLongitude: 10.1, MaxLongitude: 10.9}
		window := reliefWorldInfo.Window(area, area)[0]
		grid := domain.NewElevationGrid(dem, window, reliefWorldInfo, make([]float32, window.Rows*window.Cols))
		assert.Equal(t, 1, asked.Rows*asked.Cols)
		assert.GreaterOrEqual(t, asked.FirstRow, window.FirstRow)
		assert.Less(t, asked.FirstRow, window.FirstRow+grid.Rows())
		assert.GreaterOrEqual(t, asked.FirstCol, window.FirstCol)
		assert.Less(t, asked.FirstCol, window.FirstCol+grid.Cols())
		assert.Equal(t, asked.FirstRow, reading.Row)
		assert.Equal(t, asked.FirstCol, reading.Col)
	})

	t.Run("should propagate the repository's error unchanged", func(t *testing.T) {
		// given
		wantErr := errors.New("boom")
		m := newMocks(t)
		m.repository.EXPECT().List().Return(nil, wantErr)

		// when
		_, err := m.service.ElevationAt(40.55, 10.35)

		// then
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("should name the relief whose content cannot be read", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)
		m.reader.EXPECT().Describe(gomock.Any()).Return(reliefWorldInfo, nil)
		m.reader.EXPECT().ReadWindow(gomock.Any(), gomock.Any()).
			Return(domain.ElevationWindow{}, fmt.Errorf("%w: cut off", domain.ErrGeoDataContentUnreadable))

		// when
		_, err := m.service.ElevationAt(40.55, 10.35)

		// then
		require.ErrorIs(t, err, domain.ErrGeoDataContentUnreadable)
		assert.ErrorContains(t, err, `"dem"`)
	})

	t.Run("should name the relief whose unit is not supported", func(t *testing.T) {
		// given
		m := newMocks(t)
		dem := relief("dem", reliefWorld)
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{dem}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true)
		m.reader.EXPECT().Describe(gomock.Any()).Return(domain.ElevationGridInfo{}, fmt.Errorf("%w: unit 9999", domain.ErrElevationUnitUnsupported))

		// when
		_, err := m.service.ElevationAt(40.55, 10.35)

		// then
		require.ErrorIs(t, err, domain.ErrElevationUnitUnsupported)
		assert.ErrorContains(t, err, `"dem"`)
	})
}

// buildMocks is every port Build touches, with the data directory and the
// temporary workspace the scenarios share.
type buildMocks struct {
	repository   *mockdomain.MockGeoDataRepository
	inspector    *mockdomain.MockGeoDataInspector
	fileChecker  *mockdomain.MockFileChecker
	track        *mockapplication.MockTrackService
	catalog      *mockdomain.MockSceneCatalog
	cbersCatalog *mockdomain.MockSceneCatalog
	vector       *mockdomain.MockVectorSource
	raster       *mockdomain.MockRasterProcessor
	composer     *mockdomain.MockBaseMapComposer
	workspace    *mockdomain.MockWorkspace
	planner      *mockapplication.MockCameraPlanService
	service      application.GeoDataService

	// plan and planErr are what the default flight plan of the track is
	plan    domain.CameraPlan
	planErr error

	saved   []domain.GeoDataSource
	removed bool
}

const (
	buildDataDirectory    = "/data/geo"
	buildTemporary        = "/tmp/build-workspace"
	buildElevationPath    = buildDataDirectory + "/itaquara-elevation.tif"
	buildBaseMapPath      = buildDataDirectory + "/itaquara.mbtiles"
	buildSurroundingsPath = buildDataDirectory + "/itaquara-surroundings.mbtiles"
	buildBaseImagePath    = buildTemporary + "/base.png"
)

func newBuildMocks(t *testing.T) *buildMocks {
	mockCtrl := gomock.NewController(t)
	m := &buildMocks{
		repository:   mockdomain.NewMockGeoDataRepository(mockCtrl),
		inspector:    mockdomain.NewMockGeoDataInspector(mockCtrl),
		fileChecker:  mockdomain.NewMockFileChecker(mockCtrl),
		track:        mockapplication.NewMockTrackService(mockCtrl),
		catalog:      mockdomain.NewMockSceneCatalog(mockCtrl),
		cbersCatalog: mockdomain.NewMockSceneCatalog(mockCtrl),
		vector:       mockdomain.NewMockVectorSource(mockCtrl),
		raster:       mockdomain.NewMockRasterProcessor(mockCtrl),
		composer:     mockdomain.NewMockBaseMapComposer(mockCtrl),
		workspace:    mockdomain.NewMockWorkspace(mockCtrl),
		planner:      mockapplication.NewMockCameraPlanService(mockCtrl),
	}
	m.service = application.NewGeoDataService(m.repository, m.inspector, m.fileChecker, m.track, nil, m.dependencies(m.planner))
	// Unless a scenario sets plan or planErr, the flight with the default
	// settings sees no more than the track with its margin, so the area
	// built is that.
	m.plan = innerPlan()
	m.planner.EXPECT().Generate(gomock.Any(), buildDefaultPlan, nil).DoAndReturn(
		func(io.Reader, domain.PlanParameters, func()) (domain.CameraPlan, error) {
			return m.plan, m.planErr
		}).AnyTimes()
	// The destination files of the scenarios are not on disk, unless a
	// scenario says otherwise under another name.
	m.fileChecker.EXPECT().Exists(buildElevationPath).Return(false).AnyTimes()
	m.fileChecker.EXPECT().Exists(buildBaseMapPath).Return(false).AnyTimes()
	m.fileChecker.EXPECT().Exists(buildSurroundingsPath).Return(false).AnyTimes()
	return m
}

// dependencies are the build dependencies of the scenarios, with planner
// as the camera planner.
func (m *buildMocks) dependencies(planner application.CameraPlanService) application.GeoDataBuildDependencies {
	return application.GeoDataBuildDependencies{
		SceneCatalog:      m.catalog,
		CbersSceneCatalog: m.cbersCatalog,
		VectorSource:      m.vector,
		RasterProcessor:   m.raster,
		BaseMapComposer:   m.composer,
		Workspace:         m.workspace,
		DataDirectory:     buildDataDirectory,
		CameraPlanService: planner,
		DefaultPlan:       buildDefaultPlan,
		SliceTuning:       buildSliceTuning,
	}
}

// buildDefaultPlan and buildSliceTuning stand for the default plan
// parameters of "fly" and the slice tuning the service is given.
var (
	buildDefaultPlan = domain.PlanParameters{FrameRate: 30, Distance: domain.LevelMedium, Tilt: domain.LevelMedium}
	buildSliceTuning = domain.SliceTuning{MarginFactor: 1}
)

// zeroReader reads zeros without end.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// wideViewPlan is a flight whose opening sees 50 km around the middle of
// the scenarios' track, far past its 6 km margin.
func wideViewPlan() domain.CameraPlan {
	return domain.CameraPlan{Frames: []domain.CameraFrame{{MarkerLatitude: 45.5, MarkerLongitude: 15.5, CameraToMarkerDistance: 50000}}}
}

// innerPlan is a flight that sees only the middle of the scenarios' track:
// one frame over (45.5, 15.5), 1 km from the marker.
func innerPlan() domain.CameraPlan {
	return domain.CameraPlan{Frames: []domain.CameraFrame{{MarkerLatitude: 45.5, MarkerLongitude: 15.5, CameraToMarkerDistance: 1000}}}
}

// buildArea is the cleaned track of the scenarios — (45,15) to (46,16) —
// grown by the 6 km margin every scenario asks for.
func buildExpandedArea(t *testing.T) domain.BoundingBox {
	t.Helper()
	area, err := domain.BoundingBox{MinLatitude: 45, MaxLatitude: 46, MinLongitude: 15, MaxLongitude: 16}.Expanded(6000)
	require.NoError(t, err)
	return area
}

func (m *buildMocks) expectProbe() {
	m.raster.EXPECT().Probe(gomock.Any()).Return(domain.RasterToolInfo{Name: "GDAL", Version: "3.11.3"}, nil)
}

func (m *buildMocks) expectClean() {
	points := []domain.TrackPoint{
		builddomain.NewTrackPointBuilder().WithLatitude(45).WithLongitude(15).Build(),
		builddomain.NewTrackPointBuilder().WithLatitude(46).WithLongitude(16).Build(),
	}
	m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{Route: domain.Route{Points: points}}, nil)
}

func (m *buildMocks) expectEmptyRegistry() {
	m.repository.EXPECT().List().Return(nil, nil)
}

func (m *buildMocks) expectDataDirectory() {
	m.workspace.EXPECT().EnsureDirectory(buildDataDirectory).Return(nil)
}

func (m *buildMocks) expectTemporary() {
	m.workspace.EXPECT().NewTemporary().Return(buildTemporary, func() error {
		m.removed = true
		return nil
	}, nil)
}

// expectElevationBuilt is the elevation half of a build: cropped to the data
// directory and registered under itaquara-elevation.
func (m *buildMocks) expectElevationBuilt(t *testing.T) {
	area := buildExpandedArea(t)
	m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil)
	m.repository.EXPECT().FindByName("itaquara-elevation").Return(domain.GeoDataSource{}, false, nil)
	m.inspector.EXPECT().Inspect(buildElevationPath).Return(domain.InspectedGeoData{
		Format: domain.DataFormatGeoTIFF, Type: domain.DataTypeElevation, BoundingBox: area,
	}, nil)
}

func (m *buildMocks) expectBaseMapRegistered(t *testing.T) {
	area := buildExpandedArea(t)
	m.repository.EXPECT().FindByName("itaquara").Return(domain.GeoDataSource{}, false, nil)
	m.inspector.EXPECT().Inspect(buildBaseMapPath).Return(domain.InspectedGeoData{
		Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
	}, nil)
}

func (m *buildMocks) expectSaves(count int) {
	m.repository.EXPECT().Save(gomock.Any()).DoAndReturn(func(source domain.GeoDataSource) error {
		m.saved = append(m.saved, source)
		return nil
	}).Times(count)
}

func buildRequest(t *testing.T, style domain.BuildStyle, target domain.BuildTarget, force bool) domain.GeoDataBuildRequest {
	t.Helper()
	request, err := domain.NewGeoDataBuildRequest("itaquara", style, target, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, force)
	require.NoError(t, err)
	return request
}

func coveringScene(cloud float64) domain.SatelliteScene {
	return domain.SatelliteScene{
		ID:                "S2A_MSIL2A_20261130",
		Date:              time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC),
		CloudCoverPercent: cloud,
		ImageURL:          "https://example.invalid/S2A_MSIL2A_20261130.tif",
		Footprint:         domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20},
	}
}

func buildRoads(count int) []domain.VectorFeature {
	features := make([]domain.VectorFeature, count)
	for i := range features {
		features[i] = domain.VectorFeature{Kind: domain.FeatureKindRoad, Class: "residential"}
	}
	return features
}

func Test_geoDataService_Build(t *testing.T) {
	t.Run("should build and register the elevation first and then the hybrid base map", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		scene := coveringScene(3)
		features := buildRoads(25)

		probe := m.raster.EXPECT().Probe(gomock.Any()).Return(domain.RasterToolInfo{Name: "GDAL", Version: "3.11.3"}, nil)
		points := []domain.TrackPoint{
			builddomain.NewTrackPointBuilder().WithLatitude(45).WithLongitude(15).Build(),
			builddomain.NewTrackPointBuilder().WithLatitude(46).WithLongitude(16).Build(),
		}
		clean := m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{Route: domain.Route{Points: points}}, nil)
		list := m.repository.EXPECT().List().Return(nil, nil)
		ensure := m.workspace.EXPECT().EnsureDirectory(buildDataDirectory).Return(nil)
		crop := m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil)
		findElevation := m.repository.EXPECT().FindByName("itaquara-elevation").Return(domain.GeoDataSource{}, false, nil)
		inspectElevation := m.inspector.EXPECT().Inspect(buildElevationPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatGeoTIFF, Type: domain.DataTypeElevation, BoundingBox: area,
		}, nil)
		findScenes := m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{scene}, nil)
		download := m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).DoAndReturn(
			func(_ context.Context, _ domain.BoundingBox, progress func(domain.GeoDataBuildProgress)) ([]domain.VectorFeature, error) {
				// the source's own steps reach the caller as they are
				progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageDownloadingMapExtract, Detail: "Nordeste", HasTransfer: true,
					Transfer: domain.TransferProgress{Done: 1, Total: 2}})
				return features, nil
			})
		temporary := m.workspace.EXPECT().NewTemporary().Return(buildTemporary, func() error {
			m.removed = true
			return nil
		}, nil)
		warp := m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{scene}, area, buildBaseImagePath).Return(nil)
		var composed domain.ComposeRequest
		compose := m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, request domain.ComposeRequest) error {
				composed = request
				return nil
			})
		findBaseMap := m.repository.EXPECT().FindByName("itaquara").Return(domain.GeoDataSource{}, false, nil)
		inspectBaseMap := m.inspector.EXPECT().Inspect(buildBaseMapPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
		}, nil)
		m.expectSaves(2)
		gomock.InOrder(probe, clean, list, ensure, crop, findElevation, inspectElevation,
			findScenes, download, temporary, warp, compose, findBaseMap, inspectBaseMap)

		var stages []domain.BuildStage
		var details []string
		progress := func(p domain.GeoDataBuildProgress) {
			stages = append(stages, p.Stage)
			details = append(details, p.Detail)
		}

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), progress)

		// then
		require.NoError(t, err)
		assert.Equal(t, area, summary.Area)
		assert.Equal(t, domain.BuildStyleHybrid, summary.Style)
		assert.Equal(t, []domain.SatelliteScene{scene}, summary.Scenes)
		assert.True(t, summary.HasElevation)
		assert.Equal(t, "itaquara-elevation", summary.Elevation.Name)
		assert.Equal(t, buildElevationPath, summary.Elevation.Path)
		assert.True(t, summary.HasBaseMap)
		assert.Equal(t, "itaquara", summary.BaseMap.Name)
		assert.Equal(t, buildBaseMapPath, summary.BaseMap.Path)
		assert.Empty(t, summary.Warnings)
		assert.True(t, m.removed)

		require.Len(t, m.saved, 2)
		assert.Equal(t, "built by geodata build: Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus", m.saved[0].Origin)
		assert.Equal(t, "built by geodata build: Sentinel-2 S2A_MSIL2A_20261130 2026-11-30 + OpenStreetMap (hybrid)", m.saved[1].Origin)

		assert.Equal(t, domain.ComposeRequest{
			BaseImagePath: buildBaseImagePath,
			Area:          area,
			Style:         domain.BuildStyleHybrid,
			Imagery:       domain.ImagerySentinel,
			Labels:        domain.LabelModePlaces,
			Features:      features,
			Destination:   buildBaseMapPath,
			Name:          "itaquara",
			Attribution:   "Contains modified Copernicus Sentinel data 2026; © OpenStreetMap contributors",
		}, composed)

		assert.Equal(t, []domain.BuildStage{
			domain.BuildStageChecking,
			domain.BuildStageChecking,
			domain.BuildStagePlanningArea,
			domain.BuildStageCroppingElevation,
			domain.BuildStageRegistering,
			domain.BuildStageSearchingForScene,
			domain.BuildStageGettingMapFeatures,
			domain.BuildStageDownloadingMapExtract,
			domain.BuildStageWarpingSatelliteImagery,
			domain.BuildStageComposingBaseMap,
			domain.BuildStageRegistering,
		}, stages)
		assert.Equal(t, "GDAL 3.11.3", details[1])
	})

	t.Run("should build a detail map of the track as before and a surroundings map of everything the default flight sees", func(t *testing.T) {
		// given a default flight whose opening sees 50 km around the middle
		// of the track, far past the 6 km margin
		m := newBuildMocks(t)
		detail := buildExpandedArea(t)
		m.plan = wideViewPlan()
		area, err := domain.BuildArea(detail, m.plan.AreaOfInterest(buildSliceTuning))
		require.NoError(t, err)
		require.True(t, area.ContainsBox(detail))
		require.NotEqual(t, detail, area)
		detailScene := coveringScene(3)
		surroundingsScene := coveringScene(5)
		surroundingsScene.ID = "S2B_SURROUNDINGS"
		surroundingsScene.Footprint = domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 21}
		features := buildRoads(25)

		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		// the elevation covers the whole area, at its own resolution
		m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil)
		m.repository.EXPECT().FindByName("itaquara-elevation").Return(domain.GeoDataSource{}, false, nil)
		m.inspector.EXPECT().Inspect(buildElevationPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatGeoTIFF, Type: domain.DataTypeElevation, BoundingBox: area,
		}, nil)
		// the detail map: the detail area, its own scene, the map features
		findDetail := m.catalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).Return([]domain.SatelliteScene{detailScene}, nil)
		download := m.vector.EXPECT().Features(gomock.Any(), detail, gomock.Any()).Return(features, nil)
		m.expectTemporary()
		warpDetail := m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{detailScene}, detail, buildBaseImagePath).Return(nil)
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
		// the surroundings map: the whole area, its own scenes, no features
		findSurroundings := m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{surroundingsScene}, nil)
		warpSurroundings := m.raster.EXPECT().WarpImagery(gomock.Any(), []domain.SatelliteScene{surroundingsScene}, area, buildTemporary+"/surroundings.png").Return(nil)
		m.repository.EXPECT().FindByName("itaquara-surroundings").Return(domain.GeoDataSource{}, false, nil)
		m.inspector.EXPECT().Inspect(buildSurroundingsPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
		}, nil)
		m.expectSaves(3)
		gomock.InOrder(findDetail, download, warpDetail, findSurroundings, warpSurroundings)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, area, summary.Area)
		assert.Equal(t, detail, summary.DetailArea)
		assert.True(t, summary.HasBaseMap)
		assert.Equal(t, "itaquara", summary.BaseMap.Name)
		assert.Equal(t, []domain.SatelliteScene{detailScene}, summary.Scenes)
		assert.True(t, summary.HasSurroundings)
		assert.Equal(t, "itaquara-surroundings", summary.Surroundings.Name)
		assert.Equal(t, []domain.SatelliteScene{surroundingsScene}, summary.SurroundingsScenes)

		require.Len(t, composed, 2)
		assert.Equal(t, detail, composed[0].Area, "the detail map is composed for the detail area alone, at the detail of before")
		assert.Equal(t, features, composed[0].Features)
		assert.Equal(t, domain.LabelModePlaces, composed[0].Labels)
		assert.Equal(t, buildBaseMapPath, composed[0].Destination)
		assert.Equal(t, area, composed[1].Area)
		assert.Empty(t, composed[1].Features, "no map features on the surroundings map")
		assert.Equal(t, domain.LabelModeNone, composed[1].Labels)
		assert.Equal(t, buildSurroundingsPath, composed[1].Destination)
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026", composed[1].Attribution)

		require.Len(t, m.saved, 3)
		assert.Equal(t, []string{"itaquara-elevation", "itaquara", "itaquara-surroundings"},
			[]string{m.saved[0].Name, m.saved[1].Name, m.saved[2].Name})
		assert.Equal(t, "built by geodata build: Sentinel-2 S2B_SURROUNDINGS 2026-11-30 (hybrid surroundings)", m.saved[2].Origin)
	})

	t.Run("should shade the map style's two base maps from the one elevation it built", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		detail := buildExpandedArea(t)
		m.plan = wideViewPlan()
		area, err := domain.BuildArea(detail, m.plan.AreaOfInterest(buildSliceTuning))
		require.NoError(t, err)

		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil).Times(1)
		m.repository.EXPECT().FindByName(gomock.Any()).Return(domain.GeoDataSource{}, false, nil).Times(3)
		m.inspector.EXPECT().Inspect(gomock.Any()).Return(domain.InspectedGeoData{Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area}, nil).Times(3)
		m.vector.EXPECT().Features(gomock.Any(), detail, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().Hillshade(gomock.Any(), buildElevationPath, detail, buildBaseImagePath).Return(nil)
		m.raster.EXPECT().Hillshade(gomock.Any(), buildElevationPath, area, buildTemporary+"/surroundings.png").Return(nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Return(nil).Times(2)
		m.expectSaves(3)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleMap, domain.BuildTargetBoth, false), nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasSurroundings)
	})

	t.Run("should refuse a surroundings name already registered, before downloading anything", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.plan = wideViewPlan()
		m.expectProbe()
		m.expectClean()
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{{Name: "itaquara-surroundings", Path: "/elsewhere.mbtiles", Type: domain.DataTypeBaseMap}}, nil)
		m.fileChecker.EXPECT().Exists("/elsewhere.mbtiles").Return(false).AnyTimes()

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNameAlreadyUsed)
		assert.ErrorContains(t, err, "itaquara-surroundings")
	})

	t.Run("should say the detail map and the elevation stay registered when the surroundings map fails", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		detail := buildExpandedArea(t)
		m.plan = wideViewPlan()
		area, err := domain.BuildArea(detail, m.plan.AreaOfInterest(buildSliceTuning))
		require.NoError(t, err)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil)
		m.repository.EXPECT().FindByName(gomock.Any()).Return(domain.GeoDataSource{}, false, nil).Times(2)
		m.inspector.EXPECT().Inspect(gomock.Any()).Return(domain.InspectedGeoData{Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: detail}, nil).Times(2)
		m.catalog.EXPECT().FindScenes(gomock.Any(), detail, 20.0).Return([]domain.SatelliteScene{coveringScene(3)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), detail, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), detail, buildBaseImagePath).Return(nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Return(nil)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return(nil, nil)
		m.expectSaves(2)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrNoSceneFound)
		assert.ErrorContains(t, err, `"itaquara-elevation", "itaquara"`)
		assert.True(t, summary.HasBaseMap)
		assert.False(t, summary.HasSurroundings)
		assert.True(t, m.removed)
	})

	t.Run("should refuse, before downloading anything, when what the default flight sees is past the area limit", func(t *testing.T) {
		// given a default flight whose opening sees 200 km around the track
		m := newBuildMocks(t)
		m.plan = domain.CameraPlan{Frames: []domain.CameraFrame{{MarkerLatitude: 45.5, MarkerLongitude: 15.5, CameraToMarkerDistance: 200000}}}
		m.expectProbe()
		m.expectClean()

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "100000")
	})

	t.Run("should fail with the planning error when the default flight cannot be planned", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.planErr = domain.ErrInsufficientPoints
		m.expectProbe()
		m.expectClean()

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader("<gpx/>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInsufficientPoints)
	})

	t.Run("should refuse a track file far larger than any GPS track, before reading the track", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.track.EXPECT().Clean(gomock.Any()).Times(0)
		huge := io.LimitReader(zeroReader{}, 256<<20+1)

		// when
		_, err := m.service.Build(context.Background(), huge, buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "256 MiB")
	})

	t.Run("should plan the flight from the same track it cleans", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		var cleaned, planned string
		m.raster.EXPECT().Probe(gomock.Any()).Return(domain.RasterToolInfo{Name: "GDAL", Version: "3.11.3"}, nil)
		points := []domain.TrackPoint{
			builddomain.NewTrackPointBuilder().WithLatitude(45).WithLongitude(15).Build(),
			builddomain.NewTrackPointBuilder().WithLatitude(46).WithLongitude(16).Build(),
		}
		m.track.EXPECT().Clean(gomock.Any()).DoAndReturn(func(reader io.Reader) (domain.CleanedTrack, error) {
			data, err := io.ReadAll(reader)
			require.NoError(t, err)
			cleaned = string(data)
			return domain.CleanedTrack{Route: domain.Route{Points: points}}, nil
		})
		planner := mockapplication.NewMockCameraPlanService(gomock.NewController(t))
		planner.EXPECT().Generate(gomock.Any(), buildDefaultPlan, nil).DoAndReturn(
			func(reader io.Reader, _ domain.PlanParameters, _ func()) (domain.CameraPlan, error) {
				data, err := io.ReadAll(reader)
				require.NoError(t, err)
				planned = string(data)
				return domain.CameraPlan{}, domain.ErrInsufficientPoints
			})
		service := application.NewGeoDataService(m.repository, m.inspector, m.fileChecker, m.track, nil, m.dependencies(planner))

		// when
		_, err := service.Build(context.Background(), strings.NewReader("<gpx>track</gpx>"), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInsufficientPoints)
		assert.Equal(t, "<gpx>track</gpx>", cleaned)
		assert.Equal(t, "<gpx>track</gpx>", planned)
	})

	t.Run("should refuse before reading the track or downloading anything when the raster tool is unavailable", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.raster.EXPECT().Probe(gomock.Any()).Return(domain.RasterToolInfo{},
			fmt.Errorf("%w: gdalwarp not found; install GDAL", domain.ErrRasterToolUnavailable))
		m.track.EXPECT().Clean(gomock.Any()).Times(0)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.raster.EXPECT().CropElevation(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrRasterToolUnavailable)
	})

	t.Run("should propagate the track cleaning error", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{}, domain.ErrEmptyFile)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrEmptyFile)
	})

	t.Run("should refuse a track crossing the antimeridian before checking the registry", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		points := []domain.TrackPoint{
			builddomain.NewTrackPointBuilder().WithLatitude(-17).WithLongitude(179.9).Build(),
			builddomain.NewTrackPointBuilder().WithLatitude(-17).WithLongitude(-179.9).Build(),
		}
		m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{Route: domain.Route{Points: points}}, nil)
		m.repository.EXPECT().List().Times(0)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
	})

	t.Run("should refuse an area past the build limit before checking the registry or downloading", func(t *testing.T) {
		// given a track spanning two degrees each way, an area far past
		// what a build makes data for
		m := newBuildMocks(t)
		m.expectProbe()
		points := []domain.TrackPoint{
			builddomain.NewTrackPointBuilder().WithLatitude(0).WithLongitude(0).Build(),
			builddomain.NewTrackPointBuilder().WithLatitude(2).WithLongitude(2).Build(),
		}
		m.track.EXPECT().Clean(gomock.Any()).Return(domain.CleanedTrack{Route: domain.Route{Points: points}}, nil)
		m.repository.EXPECT().List().Times(0)
		m.raster.EXPECT().CropElevation(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.vector.EXPECT().Features(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrInvalidBuildRequest)
		assert.ErrorContains(t, err, "square kilometers")
	})

	t.Run("should refuse a name already used, without downloading anything", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.expectClean()
		existing := builddomain.NewGeoDataSourceBuilder().WithName("itaquara").Build()
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{existing}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		m.raster.EXPECT().CropElevation(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrDataSourceNameAlreadyUsed)
	})

	t.Run("should refuse when an available source already covers the area, without downloading anything", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.expectClean()
		covering := builddomain.NewGeoDataSourceBuilder().WithName("europa").WithType(domain.DataTypeBaseMap).
			WithBoundingBox(domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20}).Build()
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{covering}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		m.raster.EXPECT().CropElevation(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		// when
		_, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataAlreadyCovered)
		assert.ErrorContains(t, err, "europa")
	})

	t.Run("should refuse a destination file already on disk, without downloading anything", func(t *testing.T) {
		// given an empty registry, but the base map file of the name is
		// already there — left behind by a build whose entry was removed
		m := newBuildMocks(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.fileChecker.EXPECT().Exists(buildDataDirectory + "/pedalada-elevation.tif").Return(false)
		m.fileChecker.EXPECT().Exists(buildDataDirectory + "/pedalada.mbtiles").Return(true)
		m.raster.EXPECT().CropElevation(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.vector.EXPECT().Features(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		request, err := domain.NewGeoDataBuildRequest("pedalada", domain.BuildStyleHybrid,
			domain.BuildTargetBoth, domain.LabelModePlaces, domain.ImagerySentinel, 6000, 20, false)
		require.NoError(t, err)

		// when
		_, err = m.service.Build(context.Background(), strings.NewReader(""), request, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataAlreadyCovered)
		assert.ErrorContains(t, err, "pedalada.mbtiles")
		assert.ErrorContains(t, err, "--force")
	})

	t.Run("should replace the entries of the same names when forced", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		covering := domain.BoundingBox{MinLatitude: 40, MaxLatitude: 50, MinLongitude: 10, MaxLongitude: 20}
		m.repository.EXPECT().List().Return([]domain.GeoDataSource{
			builddomain.NewGeoDataSourceBuilder().WithName("itaquara").WithType(domain.DataTypeBaseMap).WithBoundingBox(covering).Build(),
			builddomain.NewGeoDataSourceBuilder().WithName("itaquara-elevation").WithType(domain.DataTypeElevation).WithBoundingBox(covering).Build(),
		}, nil)
		m.fileChecker.EXPECT().Exists(gomock.Any()).Return(true).AnyTimes()
		m.expectDataDirectory()
		m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).Return(nil)
		m.inspector.EXPECT().Inspect(buildElevationPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatGeoTIFF, Type: domain.DataTypeElevation, BoundingBox: area,
		}, nil)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{coveringScene(3)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), area, buildBaseImagePath).Return(nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Return(nil)
		m.inspector.EXPECT().Inspect(buildBaseMapPath).Return(domain.InspectedGeoData{
			Format: domain.DataFormatMBTiles, Type: domain.DataTypeBaseMap, BoundingBox: area,
		}, nil)
		m.repository.EXPECT().FindByName(gomock.Any()).Times(0)
		m.expectSaves(2)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, true), nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasBaseMap)
		assert.True(t, summary.HasElevation)
		require.Len(t, m.saved, 2)
	})

	t.Run("should build only the elevation when that is the target", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.expectSaves(1)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.vector.EXPECT().Features(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Times(0)
		m.workspace.EXPECT().NewTemporary().Times(0)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetElevation, false), nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasElevation)
		assert.False(t, summary.HasBaseMap)
		assert.Empty(t, summary.Scenes)
		assert.Empty(t, summary.Warnings)
	})

	t.Run("should shade a temporary elevation for the map style when only the base map is built", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		temporaryElevation := buildTemporary + "/elevation.tif"
		m.raster.EXPECT().CropElevation(gomock.Any(), area, temporaryElevation).Return(nil)
		m.raster.EXPECT().Hillshade(gomock.Any(), temporaryElevation, area, buildBaseImagePath).Return(nil)
		var composed domain.ComposeRequest
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, request domain.ComposeRequest) error {
				composed = request
				return nil
			})
		m.expectBaseMapRegistered(t)
		m.expectSaves(1)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleMap, domain.BuildTargetBaseMap, false), nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasBaseMap)
		assert.False(t, summary.HasElevation)
		assert.Empty(t, summary.Scenes)
		assert.Equal(t, domain.BuildStyleMap, composed.Style)
		assert.Equal(t, "© OpenStreetMap contributors; Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus", composed.Attribution)
		require.Len(t, m.saved, 1)
		assert.Equal(t, "built by geodata build: OpenStreetMap + Copernicus DEM GLO-30 hillshade (map)", m.saved[0].Origin)
	})

	t.Run("should not download map features for the satellite style", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{coveringScene(3)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), area, buildBaseImagePath).Return(nil)
		var composed domain.ComposeRequest
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, request domain.ComposeRequest) error {
				composed = request
				return nil
			})
		m.expectBaseMapRegistered(t)
		m.expectSaves(2)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleSatellite, domain.BuildTargetBoth, false), nil)

		// then
		require.NoError(t, err)
		assert.True(t, summary.HasBaseMap)
		assert.Nil(t, composed.Features)
		assert.Equal(t, "Contains modified Copernicus Sentinel data 2026", composed.Attribution)
	})

	t.Run("should keep the elevation registered and say so when no scene covers the area", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.expectSaves(1)
		elsewhere := coveringScene(1)
		elsewhere.Footprint = domain.BoundingBox{MinLatitude: 0, MaxLatitude: 1, MinLongitude: 0, MaxLongitude: 1}
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{elsewhere}, nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Times(0)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrNoSceneFound)
		assert.ErrorContains(t, err, "still registered")
		assert.True(t, summary.HasElevation)
		assert.False(t, summary.HasBaseMap)
	})

	t.Run("should keep the elevation registered and say so when the map features cannot be downloaded", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.expectSaves(1)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{coveringScene(3)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(nil,
			fmt.Errorf("%w: the feature source answered 504", domain.ErrGeoDataDownloadFailed))

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "still registered")
		assert.True(t, summary.HasElevation)
	})

	t.Run("should warn about a cloudy scene and sparse map features", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{coveringScene(15)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(buildRoads(3), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), area, buildBaseImagePath).Return(nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).Return(nil)
		m.expectBaseMapRegistered(t)
		m.expectSaves(2)

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		require.NoError(t, err)
		require.Len(t, summary.Warnings, 2)
		assert.Contains(t, summary.Warnings[0], "15.0% cloud cover")
		assert.Contains(t, summary.Warnings[1], "only 3 roads")
	})

	t.Run("should report an interruption the adapter already named, without a registered elevation to mention", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.raster.EXPECT().CropElevation(gomock.Any(), area, buildElevationPath).
			Return(fmt.Errorf("%w: gdalwarp stopped", domain.ErrGeoDataBuildInterrupted))

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
		assert.NotContains(t, err.Error(), "still registered")
		assert.False(t, summary.HasElevation)
	})

	t.Run("should report a cancelled context as an interruption, keeping the registered elevation", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.expectSaves(1)
		m.catalog.EXPECT().FindScenes(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		summary, err := m.service.Build(ctx, strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
		assert.ErrorContains(t, err, "still registered")
		assert.True(t, summary.HasElevation)
	})

	t.Run("should keep the elevation registered when composing the base map fails", func(t *testing.T) {
		// given
		m := newBuildMocks(t)
		area := buildExpandedArea(t)
		m.expectProbe()
		m.expectClean()
		m.expectEmptyRegistry()
		m.expectDataDirectory()
		m.expectElevationBuilt(t)
		m.expectSaves(1)
		m.catalog.EXPECT().FindScenes(gomock.Any(), area, 20.0).Return([]domain.SatelliteScene{coveringScene(3)}, nil)
		m.vector.EXPECT().Features(gomock.Any(), area, gomock.Any()).Return(buildRoads(25), nil)
		m.expectTemporary()
		m.raster.EXPECT().WarpImagery(gomock.Any(), gomock.Any(), area, buildBaseImagePath).Return(nil)
		m.composer.EXPECT().Compose(gomock.Any(), gomock.Any()).
			Return(fmt.Errorf("%w: the base image cannot be read", domain.ErrGeoDataBuildFailed))

		// when
		summary, err := m.service.Build(context.Background(), strings.NewReader(""), buildRequest(t, domain.BuildStyleHybrid, domain.BuildTargetBoth, false), nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildFailed)
		assert.ErrorContains(t, err, "still registered")
		assert.True(t, summary.HasElevation)
		assert.False(t, summary.HasBaseMap)
		assert.True(t, m.removed)
	})
}
