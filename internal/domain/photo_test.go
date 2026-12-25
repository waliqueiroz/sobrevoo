package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// photoPlan is a plan of n frames at 30 fps whose activity starts at start
// and advances one second of activity per frame, the marker walking east.
func photoPlan(n int, start time.Time) domain.CameraPlan {
	frames := make([]domain.CameraFrame, n)
	for i := range frames {
		frames[i] = domain.CameraFrame{
			Index:           i,
			ActivityElapsed: time.Duration(i) * time.Second,
			MarkerLatitude:  -13.45,
			MarkerLongitude: -39.94 + float64(i)*0.001,
		}
	}
	duration := time.Duration(n) * time.Second / 30
	plan := domain.NewCameraPlan(
		domain.PlanParameters{Duration: &duration, FrameRate: 30},
		domain.DurationModeExplicit, domain.TimeReferenceClock, "", frames, nil, true,
	)
	plan.ActivityStart = &start
	return plan
}

func aPhoto(name string, takenAt time.Time) domain.Photo {
	return domain.Photo{
		Name:    name,
		TakenAt: takenAt,
		Image:   domain.PhotoImage{Width: 2, Height: 2, Pixels: make([]domain.RGB, 4)},
	}
}

func Test_PlacePhotos(t *testing.T) {
	start := time.Date(2026, 12, 25, 10, 0, 34, 0, time.UTC)

	t.Run("should place a photo without GPS on the marker of the nearest frame", func(t *testing.T) {
		// given
		plan := photoPlan(100, start)

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{
			aPhoto("lagoa.jpg", start.Add(10*time.Second+400*time.Millisecond)),
		})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, placed, 1)
		assert.Equal(t, 10, placed[0].FrameIndex)
		assert.Equal(t, plan.Frames[10].MarkerLatitude, placed[0].Latitude)
		assert.Equal(t, plan.Frames[10].MarkerLongitude, placed[0].Longitude)
	})

	t.Run("should place a photo with GPS on its own coordinate", func(t *testing.T) {
		// given
		plan := photoPlan(100, start)
		photo := aPhoto("gps.jpg", start.Add(10*time.Second))
		photo.HasPosition = true
		photo.Latitude, photo.Longitude = -13.5, -39.9

		// when
		placed, _, err := domain.PlacePhotos(plan, []domain.Photo{photo})

		// then
		require.NoError(t, err)
		require.Len(t, placed, 1)
		assert.Equal(t, -13.5, placed[0].Latitude)
		assert.Equal(t, -39.9, placed[0].Longitude)
	})

	t.Run("should warn and leave out photos outside the activity, ordering the rest by instant", func(t *testing.T) {
		// given
		plan := photoPlan(100, start)

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{
			aPhoto("late.jpg", start.Add(200*time.Second)),
			aPhoto("second.jpg", start.Add(20*time.Second)),
			aPhoto("early.jpg", start.Add(-time.Minute)),
			aPhoto("first.jpg", start.Add(5*time.Second)),
		})

		// then
		require.NoError(t, err)
		require.Len(t, placed, 2)
		assert.Equal(t, "first.jpg", placed[0].Photo.Name)
		assert.Equal(t, "second.jpg", placed[1].Photo.Name)
		require.Len(t, warnings, 2)
		assert.Contains(t, warnings[0].String(), "outside the activity")
	})

	t.Run("should refuse a plan without the activity clock", func(t *testing.T) {
		// given
		plan := photoPlan(100, start)
		plan.ActivityStart = nil

		// when
		_, _, err := domain.PlacePhotos(plan, []domain.Photo{aPhoto("a.jpg", start)})

		// then
		assert.ErrorIs(t, err, domain.ErrPhotosRequireClock)
	})
}

func Test_GroupPhotoPins(t *testing.T) {
	t.Run("should group photos closer than the group distance into one pin with both", func(t *testing.T) {
		// given: two photos about 8 m apart, and one far away
		placed := []domain.PlacedPhoto{
			{Latitude: -13.45, Longitude: -39.94},
			{Latitude: -13.45007, Longitude: -39.94},
			{Latitude: -13.46, Longitude: -39.93},
		}

		// when
		pins := domain.GroupPhotoPins(placed)

		// then
		require.Len(t, pins, 2)
		assert.Equal(t, []int{0, 1}, pins[0].PhotoIndexes)
		assert.Equal(t, []int{2}, pins[1].PhotoIndexes)
	})
}

func Test_PhotoTimeline(t *testing.T) {
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	plan := photoPlan(300, start)
	placed := []domain.PlacedPhoto{
		{Photo: aPhoto("a.jpg", start), FrameIndex: 100},
		{Photo: aPhoto("b.jpg", start), FrameIndex: 113},
	}

	t.Run("overlay should keep the plan's frames and queue colliding cards", func(t *testing.T) {
		// when
		timeline := domain.PhotoTimeline(plan, placed, domain.DefaultPhotoConfig())

		// then: same frame count; first card centered on 100 (48 frames:
		// 76..123), second queued right after (124..171) instead of
		// overlapping, each fully opaque in the middle
		require.Len(t, timeline, 300)
		for i, frame := range timeline {
			assert.Equal(t, i, frame.PlanIndex)
		}
		require.NotNil(t, timeline[100].Card)
		assert.Equal(t, 0, timeline[100].Card.PhotoIndex)
		assert.Equal(t, 1.0, timeline[100].Card.Alpha)
		assert.Nil(t, timeline[75].Card)
		require.NotNil(t, timeline[124].Card)
		assert.Equal(t, 1, timeline[124].Card.PhotoIndex)
		assert.Nil(t, timeline[172].Card)
	})

	t.Run("pause should insert frozen frames per photo and never delay", func(t *testing.T) {
		// given
		config := domain.DefaultPhotoConfig()
		config.Mode = domain.PhotoModePause

		// when
		timeline := domain.PhotoTimeline(plan, placed, config)

		// then: 300 plan frames + 2 pauses of 60; the pause of the first
		// photo freezes plan frame 100, then the flight resumes at 101
		require.Len(t, timeline, 420)
		assert.Equal(t, 100, timeline[100].PlanIndex)
		assert.Nil(t, timeline[100].Card)
		require.NotNil(t, timeline[101].Card)
		assert.Equal(t, 100, timeline[101].PlanIndex)
		assert.Equal(t, 0, timeline[101].Card.PhotoIndex)
		assert.Less(t, timeline[101].Card.Alpha, 1.0)
		assert.Less(t, timeline[101].Card.Scale, 1.0)
		assert.Equal(t, 101, timeline[161].PlanIndex)
	})

	t.Run("no photos should be the plan itself", func(t *testing.T) {
		// when
		timeline := domain.PhotoTimeline(plan, nil, domain.DefaultPhotoConfig())

		// then
		require.Len(t, timeline, 300)
		for _, frame := range timeline {
			assert.Nil(t, frame.Card)
		}
	})
}

func Test_PhotoConfig(t *testing.T) {
	t.Run("should default to overlay with the prototype durations", func(t *testing.T) {
		config := domain.DefaultPhotoConfig()
		assert.Equal(t, domain.PhotoModeOverlay, config.Mode)
		assert.Equal(t, 1600*time.Millisecond, config.CardDuration)
		assert.Equal(t, 2*time.Second, config.PauseDuration)
		assert.NoError(t, config.Validate())
	})

	t.Run("should refuse an unknown mode and a non-positive duration", func(t *testing.T) {
		_, err := domain.ParsePhotoMode("freeze")
		assert.ErrorIs(t, err, domain.ErrInvalidPhotoOptions)

		config := domain.DefaultPhotoConfig()
		config.CardDuration = 0
		assert.ErrorIs(t, config.Validate(), domain.ErrInvalidPhotoOptions)
	})

	t.Run("the set fingerprint should change with the mode and be empty without photos", func(t *testing.T) {
		start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
		placed := []domain.PlacedPhoto{{Photo: aPhoto("a.jpg", start), FrameIndex: 1}}

		overlay := domain.NewPhotoSet(placed, domain.DefaultPhotoConfig())
		pauseConfig := domain.DefaultPhotoConfig()
		pauseConfig.Mode = domain.PhotoModePause
		pause := domain.NewPhotoSet(placed, pauseConfig)

		assert.NotEmpty(t, overlay.Fingerprint())
		assert.NotEqual(t, overlay.Fingerprint(), pause.Fingerprint())
		assert.Empty(t, domain.PhotoSet{}.Fingerprint())
	})
}
