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

	"github.com/waliqueiroz/sobrevoo/internal/application/mockapplication"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/inbound/cli"
)

const mebibyte = 1024 * 1024

// downloadReports is a download of 100 MiB in four steps, at 10 MiB/s,
// then the reading of the file in two.
func downloadReports() []domain.GeoDataBuildProgress {
	transfer := func(stage domain.BuildStage, done int64, seconds int) domain.GeoDataBuildProgress {
		return domain.GeoDataBuildProgress{
			Stage: stage, Detail: "Nordeste", HasTransfer: true,
			Transfer: domain.TransferProgress{Done: done * mebibyte, Total: 100 * mebibyte, Elapsed: time.Duration(seconds) * time.Second},
		}
	}
	return []domain.GeoDataBuildProgress{
		{Stage: domain.BuildStageGettingMapFeatures},
		{Stage: domain.BuildStageFindingMapRegion, Detail: "Nordeste (nordeste)"},
		transfer(domain.BuildStageDownloadingMapExtract, 5, 0),
		transfer(domain.BuildStageDownloadingMapExtract, 50, 5),
		transfer(domain.BuildStageDownloadingMapExtract, 55, 5),
		transfer(domain.BuildStageDownloadingMapExtract, 100, 10),
		transfer(domain.BuildStageReadingMapExtract, 50, 1),
		transfer(domain.BuildStageReadingMapExtract, 100, 2),
		{Stage: domain.BuildStageComposingBaseMap, Detail: "itaquara"},
	}
}

// executeBuildReporting runs "geodata build" with a service that reports
// reports, telling the command stderr is a terminal or not, and returns
// stderr.
func executeBuildReporting(t *testing.T, terminal bool, reports []domain.GeoDataBuildProgress) string {
	t.Helper()
	mockCtrl := gomock.NewController(t)
	mockedService := mockapplication.NewMockGeoDataService(mockCtrl)
	mockedService.EXPECT().Build(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _ io.Reader, _ domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error) {
			for _, report := range reports {
				progress(report)
			}
			return domain.GeoDataBuildSummary{}, nil
		})

	path := filepath.Join(t.TempDir(), "track.gpx")
	require.NoError(t, os.WriteFile(path, []byte("irrelevant, the service is mocked"), 0o600))
	cmd := cli.NewGeoDataBuildCommand(mockedService, domain.BuildStyleHybrid, domain.LabelModePlaces, domain.ImagerySentinel, 6, 20,
		cli.WithTerminalCheck(func(io.Writer) bool { return terminal }))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{path, "--name", "itaquara"})
	require.NoError(t, cmd.Execute())
	return errOut.String()
}

func Test_GeoDataBuildCommand_TransferProgress(t *testing.T) {
	t.Run("should log a transfer every tenth of the way, with its size, speed and time left, when stderr is not a terminal", func(t *testing.T) {
		// given/when
		stderr := executeBuildReporting(t, false, downloadReports())

		// then
		assert.Equal(t, "Getting the map features\n"+
			"Finding the OpenStreetMap region: Nordeste (nordeste)\n"+
			"Downloading the OpenStreetMap extract: Nordeste: 5.0 MiB of 100.0 MiB (5%), 0 B/s\n"+
			"Downloading the OpenStreetMap extract: Nordeste: 50.0 MiB of 100.0 MiB (50%), 10.0 MiB/s, 00:00:05 left\n"+
			"Downloading the OpenStreetMap extract: Nordeste: 100.0 MiB of 100.0 MiB (100%), 10.0 MiB/s\n"+
			"Reading the OpenStreetMap extract: Nordeste: 50.0 MiB of 100.0 MiB (50%), 50.0 MiB/s, 00:00:01 left\n"+
			"Reading the OpenStreetMap extract: Nordeste: 100.0 MiB of 100.0 MiB (100%), 50.0 MiB/s\n"+
			"Composing the base map: itaquara\n", stderr)
	})

	t.Run("should rewrite one line per transfer on a terminal, blanking what a shorter line leaves", func(t *testing.T) {
		// given
		reports := []domain.GeoDataBuildProgress{
			{Stage: domain.BuildStageDownloadingMapExtract, Detail: "Nordeste", HasTransfer: true,
				Transfer: domain.TransferProgress{Done: 50 * mebibyte, Total: 100 * mebibyte, Elapsed: 5 * time.Second}},
			{Stage: domain.BuildStageDownloadingMapExtract, Detail: "Nordeste", HasTransfer: true,
				Transfer: domain.TransferProgress{Done: 100 * mebibyte, Total: 100 * mebibyte, Elapsed: 10 * time.Second}},
			{Stage: domain.BuildStageComposingBaseMap},
		}

		// when
		stderr := executeBuildReporting(t, true, reports)

		// then
		first := "Downloading the OpenStreetMap extract: Nordeste: 50.0 MiB of 100.0 MiB (50%), 10.0 MiB/s, 00:00:05 left"
		second := "Downloading the OpenStreetMap extract: Nordeste: 100.0 MiB of 100.0 MiB (100%), 10.0 MiB/s"
		padding := ""
		for i := len(second); i < len(first); i++ {
			padding += " "
		}
		assert.Equal(t, "\r"+first+"\r"+second+padding+"\nComposing the base map\n", stderr)
	})
}
