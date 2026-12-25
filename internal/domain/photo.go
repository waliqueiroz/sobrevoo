package domain

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/photo_reader.go -package mockdomain . PhotoReader

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PhotoMode tells how a photo card meets the flight (020-track-photos):
// overlay draws the card over the moving flight — the default, the fluid
// behavior the prototypes validated — and pause freezes the flight at the
// photo's instant while the card is on screen.
type PhotoMode string

const (
	PhotoModeOverlay PhotoMode = "overlay"
	PhotoModePause   PhotoMode = "pause"
)

// ParsePhotoMode reads a photo mode by its name.
func ParsePhotoMode(name string) (PhotoMode, error) {
	switch PhotoMode(name) {
	case PhotoModeOverlay, PhotoModePause:
		return PhotoMode(name), nil
	default:
		return "", fmt.Errorf("%w: %q, expected \"overlay\" or \"pause\"", ErrInvalidPhotoOptions, name)
	}
}

// PhotoConfig is how photos are shown: the mode and how long each card
// stays. CardDuration is the card's time on screen in overlay mode;
// PauseDuration is how long the flight freezes per photo in pause mode.
// TimeShift corrects a camera clock that was off — added before matching
// only to photos whose instant came from the camera's wall clock read as
// local time (PhotoTimeSourceLocal), the one source a wrong clock can
// poison. Instants anchored by a recorded offset or by the GPS stamp are
// already absolute and stay untouched. Zero by default. The fades are
// fixed drawing constants, not configuration.
type PhotoConfig struct {
	Mode          PhotoMode
	CardDuration  time.Duration
	PauseDuration time.Duration
	TimeShift     time.Duration
}

// DefaultPhotoConfig is the behavior the prototypes validated: overlay,
// a 1.6 s card, a 2 s pause.
func DefaultPhotoConfig() PhotoConfig {
	return PhotoConfig{
		Mode:          PhotoModeOverlay,
		CardDuration:  1600 * time.Millisecond,
		PauseDuration: 2 * time.Second,
	}
}

// Validate refuses a configuration no timeline can be built from.
func (c PhotoConfig) Validate() error {
	if _, err := ParsePhotoMode(string(c.Mode)); err != nil {
		return err
	}
	if c.CardDuration <= 0 {
		return fmt.Errorf("%w: card duration %s is not greater than zero", ErrInvalidPhotoOptions, c.CardDuration)
	}
	if c.PauseDuration <= 0 {
		return fmt.Errorf("%w: pause duration %s is not greater than zero", ErrInvalidPhotoOptions, c.PauseDuration)
	}
	return nil
}

// Fingerprint is a canonical text of the configuration, which takes part in
// the identification of a set of frames (FrameSetID).
func (c PhotoConfig) Fingerprint() string {
	fingerprint := string(c.Mode) + "|" +
		strconv.FormatInt(int64(c.CardDuration), 10) + "|" +
		strconv.FormatInt(int64(c.PauseDuration), 10)
	if c.TimeShift != 0 {
		fingerprint += "|shift=" + strconv.FormatInt(int64(c.TimeShift), 10)
	}
	return fingerprint
}

// PhotoImage is a decoded photo: Width×Height pixels, row-major.
type PhotoImage struct {
	Width  int
	Height int
	Pixels []RGB
}

// At is the pixel at (x, y); the caller keeps both inside the image.
func (im PhotoImage) At(x, y int) RGB {
	return im.Pixels[y*im.Width+x]
}

// PhotoTimeSource is where a photo's instant came from, which decides
// whether a camera-clock correction may move it: only a wall-clock time
// read as local time can be wrong by the clock being off. A time anchored
// by its recorded offset, and the GPS stamp (UTC from the satellite), are
// already absolute.
type PhotoTimeSource string

const (
	// PhotoTimeSourceLocal is DateTimeOriginal read in the machine's
	// local time zone, with no usable offset and no GPS stamp. It is
	// also the zero value, so a Photo built without a source is treated
	// as the unanchored wall clock it most likely is.
	PhotoTimeSourceLocal PhotoTimeSource = "local"
	// PhotoTimeSourceOffset is DateTimeOriginal in its recorded
	// OffsetTimeOriginal.
	PhotoTimeSourceOffset PhotoTimeSource = "offset"
	// PhotoTimeSourceGPS is the GPS date/time stamp, recorded in UTC.
	PhotoTimeSourceGPS PhotoTimeSource = "gps"
)

// Photo is one picture taken along the track, as read from its file: when
// it was taken (absolute, from EXIF) and where that instant came from,
// where (only when the file carries a GPS position) and the decoded
// image, already oriented.
type Photo struct {
	Name        string
	TakenAt     time.Time
	TimeSource  PhotoTimeSource
	HasPosition bool
	Latitude    float64
	Longitude   float64
	Image       PhotoImage
}

// PhotoWarning is a photo that was left out, and why: the run continues
// without it, but never in silence.
type PhotoWarning struct {
	Name   string
	Reason string
}

func (w PhotoWarning) String() string {
	return w.Name + ": " + w.Reason
}

// PhotoReader reads the photos the user pointed at — files and directories
// of files — decoding each image and its EXIF. A path that does not exist
// or cannot be read is an error; a file that is not a usable photo (no
// EXIF time, unreadable image) is a warning and is left out. Concrete
// implementations live in internal/infra/outbound.
type PhotoReader interface {
	Read(paths []string) ([]Photo, []PhotoWarning, error)
}

// PlacedPhoto is a photo matched to a camera plan: the plan frame nearest
// its instant, and where its pin stands — the photo's own GPS position
// when it has one, the activity marker's position at that frame when it
// does not (the clock of the track says where the photographer was).
type PlacedPhoto struct {
	Photo      Photo
	FrameIndex int
	Latitude   float64
	Longitude  float64
}

// PlacePhotos matches photos to plan by the clock: a photo's instant minus
// the plan's ActivityStart is an activity elapsed, and the frame whose
// ActivityElapsed is nearest is its frame. Before matching, the config's
// TimeShift corrects the photos whose instant came from an unanchored
// wall clock (PhotoTimeSourceLocal, including the zero value); instants
// anchored by a recorded offset or the GPS stamp are never shifted — a
// wrong camera clock cannot have poisoned them, and shifting them would
// move a right time to a wrong one. Photos taken before the activity
// started or after it ended are warnings, left out — a position is never
// invented for them. In overlay mode a photo whose card the queue pushes
// past the end of the flight — or leaves only a blink of it, less than
// the fades and a frame at full opacity — is likewise a warning, left
// out: it is not counted as placed and gets no pin, rather than
// vanishing in silence or flashing for a frame (pause mode always fits,
// by lengthening the video). The result is
// ordered by instant. A plan without an activity start (its time reference
// is distance) cannot place photos at all: ErrPhotosRequireClock.
func PlacePhotos(plan CameraPlan, photos []Photo, config PhotoConfig) ([]PlacedPhoto, []PhotoWarning, error) {
	if plan.ActivityStart == nil {
		return nil, nil, fmt.Errorf("%w: the track has no timestamps, so a photo cannot be matched to it by the clock", ErrPhotosRequireClock)
	}
	if len(plan.Frames) == 0 {
		return nil, nil, fmt.Errorf("%w: the plan has no frames", ErrPhotosRequireClock)
	}

	start := *plan.ActivityStart
	end := start.Add(plan.Frames[len(plan.Frames)-1].ActivityElapsed)

	ordered := append([]Photo{}, photos...)
	if config.TimeShift != 0 {
		for i := range ordered {
			if ordered[i].TimeSource == "" || ordered[i].TimeSource == PhotoTimeSourceLocal {
				ordered[i].TakenAt = ordered[i].TakenAt.Add(config.TimeShift)
			}
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].TakenAt.Before(ordered[j].TakenAt) })

	var placed []PlacedPhoto
	var warnings []PhotoWarning
	for _, photo := range ordered {
		if photo.TakenAt.Before(start) || photo.TakenAt.After(end) {
			warnings = append(warnings, PhotoWarning{
				Name:   photo.Name,
				Reason: fmt.Sprintf("taken at %s, outside the activity (%s to %s); left out", photo.TakenAt.Format("15:04:05"), start.Format("15:04:05"), end.Format("15:04:05")),
			})
			continue
		}
		elapsed := photo.TakenAt.Sub(start)
		index := nearestFrame(plan, elapsed)
		frame := plan.Frames[index]
		latitude, longitude := frame.MarkerLatitude, frame.MarkerLongitude
		if photo.HasPosition {
			latitude, longitude = photo.Latitude, photo.Longitude
		}
		placed = append(placed, PlacedPhoto{
			Photo:      photo,
			FrameIndex: index,
			Latitude:   latitude,
			Longitude:  longitude,
		})
	}

	if config.Mode != PhotoModePause {
		starts := overlayCardStarts(len(plan.Frames), placed, framesForDuration(plan, config.CardDuration), framesForDuration(plan, PhotoFadeOverlay))
		shown := placed[:0]
		for i, photo := range placed {
			if starts[i] < 0 {
				warnings = append(warnings, PhotoWarning{
					Name:   photo.Photo.Name,
					Reason: "its card does not fit before the end of the flight in overlay mode; left out — use --photo-mode pause or a shorter --photo-duration to show it",
				})
				continue
			}
			shown = append(shown, photo)
		}
		placed = shown
	}
	return placed, warnings, nil
}

// nearestFrame is the index of the frame whose ActivityElapsed is closest
// to elapsed; ties go to the earlier frame.
func nearestFrame(plan CameraPlan, elapsed time.Duration) int {
	best := 0
	bestDistance := absDuration(plan.Frames[0].ActivityElapsed - elapsed)
	for i, frame := range plan.Frames[1:] {
		if distance := absDuration(frame.ActivityElapsed - elapsed); distance < bestDistance {
			best, bestDistance = i+1, distance
		}
	}
	return best
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// PhotoPin is one camera icon on the trail: a place, and the photos taken
// there. Photos whose pins would stand on top of each other — closer than
// PhotoPinGroupMeters — share one pin, which carries their count, the way
// Relive groups them.
type PhotoPin struct {
	Latitude     float64
	Longitude    float64
	PhotoIndexes []int
}

// PhotoPinGroupMeters is how close two photo places must be to share a pin.
const PhotoPinGroupMeters = 25.0

// GroupPhotoPins clusters placed photos into pins by place: a photo joins
// the first pin whose place is within PhotoPinGroupMeters of its own, and
// starts a new pin otherwise. Pins keep the order their first photo came.
func GroupPhotoPins(placed []PlacedPhoto) []PhotoPin {
	var pins []PhotoPin
	for i, photo := range placed {
		joined := false
		for j := range pins {
			if groundDistanceMeters(pins[j].Latitude, pins[j].Longitude, photo.Latitude, photo.Longitude) <= PhotoPinGroupMeters {
				pins[j].PhotoIndexes = append(pins[j].PhotoIndexes, i)
				joined = true
				break
			}
		}
		if !joined {
			pins = append(pins, PhotoPin{
				Latitude:     photo.Latitude,
				Longitude:    photo.Longitude,
				PhotoIndexes: []int{i},
			})
		}
	}
	return pins
}

// groundDistanceMeters is the haversine distance between two coordinates.
func groundDistanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	phi1, phi2 := degreesToRadians(lat1), degreesToRadians(lat2)
	deltaPhi := degreesToRadians(lat2 - lat1)
	deltaLambda := degreesToRadians(lon2 - lon1)
	hav := math.Sin(deltaPhi/2)*math.Sin(deltaPhi/2) +
		math.Cos(phi1)*math.Cos(phi2)*math.Sin(deltaLambda/2)*math.Sin(deltaLambda/2)
	return 2 * earthRadiusMeters * math.Asin(math.Min(1, math.Sqrt(hav)))
}

// CardState is a photo card on screen in one output frame: which photo,
// how opaque (0 to 1, the fade), and at what scale (the pause mode's
// entrance; 1 in overlay).
type CardState struct {
	PhotoIndex int
	Alpha      float64
	Scale      float64
}

// OutputFrame is one frame of the finished video: the plan frame it draws,
// the card on screen in it (nil when none), and the photos whose pin is
// highlighted — the card's photo, while its card is up.
type OutputFrame struct {
	PlanIndex int
	Card      *CardState
}

// PhotoTimeline maps the frames of the finished video to plan frames and
// card states, under config. In overlay mode the output is the plan itself,
// frame for frame, with each card centered on its photo's frame; cards that
// would overlap queue — the next starts right after the previous leaves,
// accepting the delay the prototypes showed — and a card at the end is
// pulled back to fit whole, without overlapping the previous one. In pause mode each photo
// inserts PauseDuration of frozen frames at its instant, the card fading
// and scaling in and out inside the pause; the flight resumes where it
// stopped, so the video grows by the pauses and nothing is ever delayed.
// The card fades the prototypes validated: a quarter second over the
// moving flight, a little slower inside a pause, where the scale entrance
// shares the same span. Fixed drawing constants, not configuration.
const (
	PhotoFadeOverlay = 250 * time.Millisecond
	PhotoFadePause   = 300 * time.Millisecond
)

func PhotoTimeline(plan CameraPlan, placed []PlacedPhoto, config PhotoConfig) []OutputFrame {
	if config.Mode == PhotoModePause {
		return pauseTimeline(plan, placed, framesForDuration(plan, config.PauseDuration), framesForDuration(plan, PhotoFadePause))
	}
	return overlayTimeline(plan, placed, framesForDuration(plan, config.CardDuration), framesForDuration(plan, PhotoFadeOverlay))
}

// framesForDuration is how many output frames a duration lasts at the
// plan's frame rate, at least one.
func framesForDuration(plan CameraPlan, d time.Duration) int {
	frameRate := plan.Parameters.FrameRate
	if frameRate <= 0 {
		frameRate = 30
	}
	return max(1, int(math.Round(d.Seconds()*frameRate)))
}

// overlayCardStarts is where each placed photo's card starts in overlay
// mode, or -1 for a card the queue leaves no room worth showing at the
// end of the flight. Cards queue: each starts centered on its photo's
// frame, or right after the previous card leaves, whichever is later. A
// card that would run past the end is pulled back to end with the flight
// — the last frame's photo gets its whole card — but never back over the
// previous card. What the queue leaves of a card must still be a card:
// at least the fade in, one frame at full opacity and the fade out
// (2*fadeFrames+1 frames, or the whole card when the card itself is
// shorter than that). Less than that is a blink at full opacity, not a
// showing, so the card does not fit (-1) and PlacePhotos leaves that
// photo out with a warning; a rejected card consumes no room. A card the
// queue leaves at least that much of the end for still shows, cut by the
// end of the flight.
func overlayCardStarts(frameCount int, placed []PlacedPhoto, cardFrames, fadeFrames int) []int {
	minimumVisible := min(cardFrames, 2*fadeFrames+1, frameCount)
	starts := make([]int, len(placed))
	nextFree := 0
	for i, photo := range placed {
		start := max(photo.FrameIndex-cardFrames/2, nextFree)
		if start+cardFrames > frameCount {
			start = max(nextFree, frameCount-cardFrames)
		}
		start = max(start, 0)
		if frameCount-start < minimumVisible {
			starts[i] = -1
			continue
		}
		starts[i] = start
		nextFree = min(start+cardFrames, frameCount)
	}
	return starts
}

func overlayTimeline(plan CameraPlan, placed []PlacedPhoto, cardFrames, fadeFrames int) []OutputFrame {
	output := make([]OutputFrame, len(plan.Frames))
	for i := range output {
		output[i].PlanIndex = i
	}

	for photoIndex, start := range overlayCardStarts(len(output), placed, cardFrames, fadeFrames) {
		if start < 0 {
			continue // PlacePhotos leaves such a photo out, with a warning
		}
		end := min(start+cardFrames, len(output))
		for frame := start; frame < end; frame++ {
			alpha := fadeAlpha(frame-start, end-start, fadeFrames)
			output[frame].Card = &CardState{PhotoIndex: photoIndex, Alpha: alpha, Scale: 1}
		}
	}
	return output
}

func pauseTimeline(plan CameraPlan, placed []PlacedPhoto, pauseFrames, fadeFrames int) []OutputFrame {
	byFrame := make(map[int][]int)
	for photoIndex, photo := range placed {
		byFrame[photo.FrameIndex] = append(byFrame[photo.FrameIndex], photoIndex)
	}

	var output []OutputFrame
	for index := range plan.Frames {
		output = append(output, OutputFrame{PlanIndex: index})
		for _, photoIndex := range byFrame[index] {
			for step := 0; step < pauseFrames; step++ {
				alpha := fadeAlpha(step, pauseFrames, fadeFrames)
				scale := 0.92 + 0.08*entranceProgress(step, fadeFrames)
				output = append(output, OutputFrame{
					PlanIndex: index,
					Card:      &CardState{PhotoIndex: photoIndex, Alpha: alpha, Scale: scale},
				})
			}
		}
	}
	return output
}

// fadeAlpha is the opacity at step of a card that stays total frames,
// fading in over the first fade frames and out over the last fade.
func fadeAlpha(step, total, fade int) float64 {
	if fade <= 0 || total <= 2*fade {
		return 1
	}
	switch {
	case step < fade:
		return float64(step+1) / float64(fade+1)
	case step >= total-fade:
		return float64(total-step) / float64(fade+1)
	default:
		return 1
	}
}

// entranceProgress goes 0 to 1 over the first fade frames.
func entranceProgress(step, fade int) float64 {
	if fade <= 0 || step >= fade {
		return 1
	}
	return float64(step+1) / float64(fade+1)
}

// PhotoSet is everything drawing frames with photos needs: the placed
// photos, their pins and the configuration. The zero value is no photos,
// and frames drawn with it are exactly the frames drawn before this stage.
type PhotoSet struct {
	Placed []PlacedPhoto
	Pins   []PhotoPin
	Config PhotoConfig
}

// NewPhotoSet assembles a set from placed photos under config.
func NewPhotoSet(placed []PlacedPhoto, config PhotoConfig) PhotoSet {
	return PhotoSet{Placed: placed, Pins: GroupPhotoPins(placed), Config: config}
}

// Empty says whether the set has no photo to show.
func (s PhotoSet) Empty() bool {
	return len(s.Placed) == 0
}

// Fingerprint identifies the set for FrameSetID: the configuration and,
// per photo, its name, instant, place and a hash of its pixels — changing
// any photo, or the mode, is another set of frames. Empty for no photos,
// so sets drawn without photos keep the identification they always had.
func (s PhotoSet) Fingerprint() string {
	if s.Empty() {
		return ""
	}
	hash := sha256.New()
	writeText := func(text string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		hash.Write(size[:])
		hash.Write([]byte(text))
	}
	writeText(s.Config.Fingerprint())
	for _, placed := range s.Placed {
		writeText(placed.Photo.Name)
		writeText(placed.Photo.TakenAt.UTC().Format(time.RFC3339Nano))
		writeText(strconv.Itoa(placed.FrameIndex))
		writeText(strconv.FormatFloat(placed.Latitude, 'g', -1, 64))
		writeText(strconv.FormatFloat(placed.Longitude, 'g', -1, 64))
		image := placed.Photo.Image
		writeText(strconv.Itoa(image.Width) + "x" + strconv.Itoa(image.Height))
		pixels := make([]byte, 0, len(image.Pixels)*3)
		for _, pixel := range image.Pixels {
			pixels = append(pixels, pixel.R, pixel.G, pixel.B)
		}
		hash.Write(pixels)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// DescribePhotos is the one-line summary of a placement, for the commands
// to print: how many photos, in how many pins, under which mode.
func DescribePhotos(set PhotoSet) string {
	if set.Empty() {
		return "no photos"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d photo(s) in %d pin(s), mode %s", len(set.Placed), len(set.Pins), set.Config.Mode)
	return b.String()
}
