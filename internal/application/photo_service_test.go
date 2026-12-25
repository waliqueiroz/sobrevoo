package application_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/domain/mockdomain"
)

func Test_photoService_Load(t *testing.T) {
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	frames := make([]domain.CameraFrame, 60)
	for i := range frames {
		frames[i] = domain.CameraFrame{Index: i, ActivityElapsed: time.Duration(i) * time.Second}
	}
	duration := 2 * time.Second
	plan := domain.NewCameraPlan(
		domain.PlanParameters{Duration: &duration, FrameRate: 30},
		domain.DurationModeExplicit, domain.TimeReferenceClock, "", frames, nil, true,
	)
	plan.ActivityStart = &start

	t.Run("should place the read photos and join the warnings", func(t *testing.T) {
		// given
		reader := mockdomain.NewMockPhotoReader(gomock.NewController(t))
		reader.EXPECT().Read([]string{"fotos"}).Return(
			[]domain.Photo{{Name: "a.jpg", TakenAt: start.Add(10 * time.Second)}},
			[]domain.PhotoWarning{{Name: "b.jpg", Reason: "no EXIF time"}},
			nil,
		)
		service := application.NewPhotoService(reader)

		// when
		set, warnings, err := service.Load(plan, []string{"fotos"}, domain.DefaultPhotoConfig())

		// then
		require.NoError(t, err)
		require.Len(t, set.Placed, 1)
		assert.Equal(t, 10, set.Placed[0].FrameIndex)
		require.Len(t, warnings, 1)
	})

	t.Run("should shift an unanchored photo instant by the configured correction before placing", func(t *testing.T) {
		// given: a photo taken 30 seconds before the activity by a
		// camera clock one minute behind
		reader := mockdomain.NewMockPhotoReader(gomock.NewController(t))
		reader.EXPECT().Read([]string{"fotos"}).Return(
			[]domain.Photo{{Name: "a.jpg", TakenAt: start.Add(-30 * time.Second)}},
			nil, nil,
		)
		service := application.NewPhotoService(reader)
		config := domain.DefaultPhotoConfig()
		config.TimeShift = time.Minute

		// when
		set, warnings, err := service.Load(plan, []string{"fotos"}, config)

		// then: placed 30 seconds into the activity, at frame 30
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, set.Placed, 1)
		assert.Equal(t, 30, set.Placed[0].FrameIndex)
		assert.True(t, set.Placed[0].Photo.TakenAt.Equal(start.Add(30*time.Second)))
	})

	t.Run("should read nothing when no path is given", func(t *testing.T) {
		// given: a reader with no expectation — any call fails the test
		service := application.NewPhotoService(mockdomain.NewMockPhotoReader(gomock.NewController(t)))

		// when
		set, warnings, err := service.Load(plan, nil, domain.PhotoConfig{})

		// then
		require.NoError(t, err)
		assert.True(t, set.Empty())
		assert.Empty(t, warnings)
	})

	t.Run("should refuse an invalid config before reading", func(t *testing.T) {
		service := application.NewPhotoService(mockdomain.NewMockPhotoReader(gomock.NewController(t)))

		_, _, err := service.Load(plan, []string{"fotos"}, domain.PhotoConfig{Mode: "freeze"})

		assert.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)
	})

	t.Run("should pass a reader error through", func(t *testing.T) {
		reader := mockdomain.NewMockPhotoReader(gomock.NewController(t))
		reader.EXPECT().Read(gomock.Any()).Return(nil, nil, errors.New("no such directory"))
		service := application.NewPhotoService(reader)

		_, _, err := service.Load(plan, []string{"nada"}, domain.DefaultPhotoConfig())

		assert.ErrorContains(t, err, "no such directory")
	})
}
