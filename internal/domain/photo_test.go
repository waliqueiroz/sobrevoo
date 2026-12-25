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
		}, domain.DefaultPhotoConfig())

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
		placed, _, err := domain.PlacePhotos(plan, []domain.Photo{photo}, domain.DefaultPhotoConfig())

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
		}, domain.DefaultPhotoConfig())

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
		_, _, err := domain.PlacePhotos(plan, []domain.Photo{aPhoto("a.jpg", start)}, domain.DefaultPhotoConfig())

		// then
		assert.ErrorIs(t, err, domain.ErrPhotosRequireClock)
	})
}

func Test_PlacePhotos_OverlayQueueAtTheEnd(t *testing.T) {
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("should warn and leave out the photos whose cards the queue pushes past the end", func(t *testing.T) {
		// given: ten photos on frames 250 to 259 of a 300-frame plan; at
		// 30 fps a 1.6 s card is 48 frames, so the first card runs
		// 226..273, the second queues at 274 and is cut by the end, and
		// the other eight have no frame left
		plan := photoPlan(300, start)
		var photos []domain.Photo
		for i := 0; i < 10; i++ {
			photos = append(photos, aPhoto(string(rune('a'+i))+".jpg", start.Add(time.Duration(250+i)*time.Second)))
		}

		// when
		placed, warnings, err := domain.PlacePhotos(plan, photos, domain.DefaultPhotoConfig())

		// then
		require.NoError(t, err)
		require.Len(t, placed, 2)
		assert.Equal(t, "a.jpg", placed[0].Photo.Name)
		assert.Equal(t, "b.jpg", placed[1].Photo.Name)
		require.Len(t, warnings, 8)
		assert.Equal(t, "c.jpg", warnings[0].Name)
		assert.Equal(t, "j.jpg", warnings[7].Name)
		assert.Contains(t, warnings[0].Reason, "--photo-mode pause")
		assert.Contains(t, warnings[0].Reason, "--photo-duration")
		// and the dropped photos are not counted as placed
		assert.Contains(t, domain.DescribePhotos(domain.NewPhotoSet(placed, domain.DefaultPhotoConfig())), "2 photo(s)")
	})

	t.Run("should keep every photo in pause mode, which lengthens the video instead", func(t *testing.T) {
		// given
		plan := photoPlan(300, start)
		var photos []domain.Photo
		for i := 0; i < 10; i++ {
			photos = append(photos, aPhoto(string(rune('a'+i))+".jpg", start.Add(time.Duration(250+i)*time.Second)))
		}
		config := domain.DefaultPhotoConfig()
		config.Mode = domain.PhotoModePause

		// when
		placed, warnings, err := domain.PlacePhotos(plan, photos, config)

		// then
		require.NoError(t, err)
		assert.Len(t, placed, 10)
		assert.Empty(t, warnings)
	})

	t.Run("should warn and leave out a card the queue leaves only one frame for", func(t *testing.T) {
		// given: the first card runs 251..298, so the queue leaves the
		// photo on the last frame a single frame — a blink at full
		// opacity, not a card anyone can see
		plan := photoPlan(300, start)

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{
			aPhoto("a.jpg", start.Add(275*time.Second)),
			aPhoto("last.jpg", start.Add(299*time.Second)),
		}, domain.DefaultPhotoConfig())

		// then
		require.NoError(t, err)
		require.Len(t, placed, 1)
		assert.Equal(t, "a.jpg", placed[0].Photo.Name)
		require.Len(t, warnings, 1)
		assert.Equal(t, "last.jpg", warnings[0].Name)
		assert.Contains(t, warnings[0].Reason, "--photo-mode pause")
		assert.Contains(t, domain.DescribePhotos(domain.NewPhotoSet(placed, domain.DefaultPhotoConfig())), "1 photo(s)")
	})

	t.Run("should keep a card the queue leaves exactly the fades and a full-opacity frame", func(t *testing.T) {
		// given: the first card runs 235..282, leaving the last photo
		// 283..299 — 17 frames, the 8-frame fade in, one frame at full
		// opacity and the 8-frame fade out
		plan := photoPlan(300, start)

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{
			aPhoto("a.jpg", start.Add(259*time.Second)),
			aPhoto("last.jpg", start.Add(299*time.Second)),
		}, domain.DefaultPhotoConfig())

		// then
		require.NoError(t, err)
		assert.Len(t, placed, 2)
		assert.Empty(t, warnings)
		timeline := domain.PhotoTimeline(plan, placed, domain.DefaultPhotoConfig())
		require.NotNil(t, timeline[283].Card)
		assert.Equal(t, 1, timeline[283].Card.PhotoIndex)
		require.NotNil(t, timeline[291].Card)
		assert.Equal(t, 1.0, timeline[291].Card.Alpha)
	})

	t.Run("should pull the card of a photo on the last frame back to fit whole", func(t *testing.T) {
		// given
		plan := photoPlan(300, start)
		placed, warnings, err := domain.PlacePhotos(plan,
			[]domain.Photo{aPhoto("last.jpg", start.Add(299*time.Second))}, domain.DefaultPhotoConfig())
		require.NoError(t, err)
		require.Len(t, placed, 1)
		assert.Empty(t, warnings)

		// when
		timeline := domain.PhotoTimeline(plan, placed, domain.DefaultPhotoConfig())

		// then: the whole 48-frame card, 252..299, instead of the
		// centered 275..299 cut by the end
		require.Len(t, timeline, 300)
		assert.Nil(t, timeline[251].Card)
		for frame := 252; frame < 300; frame++ {
			require.NotNil(t, timeline[frame].Card, "frame %d", frame)
			assert.Equal(t, 0, timeline[frame].Card.PhotoIndex)
		}
		assert.Equal(t, 1.0, timeline[299-24].Card.Alpha)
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

		shiftedConfig := domain.DefaultPhotoConfig()
		shiftedConfig.TimeShift = time.Hour
		shifted := domain.NewPhotoSet(placed, shiftedConfig)
		assert.NotEqual(t, overlay.Fingerprint(), shifted.Fingerprint(),
			"a time shift is another set of frames")
		assert.Empty(t, domain.PhotoSet{}.Fingerprint())
	})
}

func Test_PlacePhotos_TimeShift(t *testing.T) {
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	plan := photoPlan(300, start)
	config := domain.DefaultPhotoConfig()
	config.TimeShift = time.Hour

	t.Run("should shift only the unanchored wall-clock time in a mixed set", func(t *testing.T) {
		// given: three photos all recorded an hour before the activity
		// started, one per time source — only the wall clock read as
		// local time can be the wrong camera clock the shift corrects;
		// the offset-anchored and GPS times are already absolute, so
		// they stay an hour early and fall outside the activity
		local := aPhoto("local.jpg", start.Add(-time.Hour+30*time.Second))
		local.TimeSource = domain.PhotoTimeSourceLocal
		offset := aPhoto("offset.jpg", start.Add(-time.Hour+30*time.Second))
		offset.TimeSource = domain.PhotoTimeSourceOffset
		gps := aPhoto("gps.jpg", start.Add(-time.Hour+30*time.Second))
		gps.TimeSource = domain.PhotoTimeSourceGPS

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{local, offset, gps}, config)

		// then
		require.NoError(t, err)
		require.Len(t, placed, 1)
		assert.Equal(t, "local.jpg", placed[0].Photo.Name)
		assert.Equal(t, 30, placed[0].FrameIndex)
		assert.True(t, placed[0].Photo.TakenAt.Equal(start.Add(30*time.Second)))
		require.Len(t, warnings, 2)
		assert.Equal(t, "offset.jpg", warnings[0].Name)
		assert.Equal(t, "gps.jpg", warnings[1].Name)
	})

	t.Run("should not move anchored times that are already inside the activity", func(t *testing.T) {
		// given
		offset := aPhoto("offset.jpg", start.Add(30*time.Second))
		offset.TimeSource = domain.PhotoTimeSourceOffset
		gps := aPhoto("gps.jpg", start.Add(40*time.Second))
		gps.TimeSource = domain.PhotoTimeSourceGPS

		// when
		placed, warnings, err := domain.PlacePhotos(plan, []domain.Photo{offset, gps}, config)

		// then: frames and instants exactly as recorded, shift or not
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, placed, 2)
		assert.Equal(t, 30, placed[0].FrameIndex)
		assert.Equal(t, 40, placed[1].FrameIndex)
		assert.True(t, placed[0].Photo.TakenAt.Equal(start.Add(30*time.Second)))
		assert.True(t, placed[1].Photo.TakenAt.Equal(start.Add(40*time.Second)))
	})
}
