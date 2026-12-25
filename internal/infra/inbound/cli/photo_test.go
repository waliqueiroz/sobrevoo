package cli_test

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/inbound/cli"
)

// The photo flags are shared by the commands that draw the flight; "fly"
// parses them before anything else runs, so it is where their refusals
// are checked (020-track-photos).
func Test_PhotoFlags(t *testing.T) {
	t.Run("should refuse an unknown photo mode with the domain code, not a usage error", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photos", "fotos", "--photo-mode", "freeze")

		// then
		require.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)
		assert.Equal(t, 67, cli.ExitCode(err))
		assert.ErrorContains(t, err, `"freeze", expected "overlay" or "pause"`)
	})

	t.Run("should refuse a non-positive photo duration with the domain code", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photos", "fotos", "--photo-duration", "-1")

		// then
		require.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)
		assert.Equal(t, 67, cli.ExitCode(err))
	})

	t.Run("should refuse a photo duration that is not a number with the domain code", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photos", "fotos", "--photo-duration", "abc")

		// then
		require.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)
		assert.Equal(t, 67, cli.ExitCode(err))
		assert.ErrorContains(t, err, "--photo-duration")
	})

	t.Run("should refuse a photo mode without photos as a usage error", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photo-mode", "pause")

		// then
		require.Error(t, err)
		assert.Equal(t, 2, cli.ExitCode(err))
		assert.ErrorContains(t, err, "require --photos")
	})

	t.Run("should refuse an invalid photo time shift with the domain code", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photos", "fotos", "--photo-time-shift", "amanha")

		// then
		require.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)
		assert.Equal(t, 67, cli.ExitCode(err))
		assert.ErrorContains(t, err, "--photo-time-shift")
	})

	t.Run("should refuse a photo time shift without photos as a usage error", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photo-time-shift", "+1h")

		// then
		require.Error(t, err)
		assert.Equal(t, 2, cli.ExitCode(err))
		assert.ErrorContains(t, err, "require --photos")
	})

	t.Run("should pass a signed photo time shift to the flight", func(t *testing.T) {
		// given
		m := newFlightCommandMocks(t)
		m.EXPECT().Fly(gomock.Any(), gomock.Any(), gomock.Cond(func(x any) bool {
			request := x.(domain.FlightRequest)
			return request.PhotoConfig.TimeShift == -90*time.Second &&
				len(request.Photos) == 1 && request.Photos[0] == "fotos"
		}), gomock.Any()).DoAndReturn(
			func(_ context.Context, _ io.Reader, _ domain.FlightRequest, _ func(domain.FlightProgress)) (domain.FlightSummary, error) {
				return aFlight(), nil
			})

		// when
		_, _, err := executeFlyCommand(t, m, aTrackFile(t), "--output", "flight.mp4",
			"--photos", "fotos", "--photo-time-shift=-90s")

		// then
		require.NoError(t, err)
	})
}
