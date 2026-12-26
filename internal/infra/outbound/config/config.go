// Package config implements the adapter responsible for resolving Sobrevoo's
// internal configuration values (Constitution Principle VIII — configuration
// is injected from an adapter, never read directly by the core). At this
// stage there is no external configuration source (env var or file); Load
// returns fixed defaults, but callers already receive them through this
// adapter so a future configuration source can be introduced without
// changing the application layer's signature.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// registryFileName is the geo data registry's file name inside the
// directory returned by os.UserHomeDir() (research.md item 5). The data and
// cache directories of "geodata build" (018-geo-data-build) live beside it,
// under the same directory.
const registryDir = ".sobrevoo"
const registryFileName = "registry.json"
const dataDirName = "data"
const cacheDirName = "cache"

// Level is a low/medium/high choice, as the configuration expresses it. It
// belongs to this package, not to the domain: the composition root maps it
// to domain.Level where it is needed.
type Level string

const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// LevelValues holds one value per Level.
type LevelValues struct {
	Low    float64
	Medium float64
	High   float64
}

// CameraTuning holds the heuristic constants of camera planning (the third
// stage): smoothness limits, opening/closing, stop compression, the automatic
// duration and the per-level tables. Initial values, meant to be adjusted once
// rendering shows how the flight really looks
// (specs/003-camera-path-planning/research.md, item 12). The composition root
// maps it to the domain's own CameraTuning.
type CameraTuning struct {
	OpeningFraction float64
	ClosingFraction float64

	StopSpeedMetersPerSecond float64
	StopMinDuration          time.Duration
	StopCappedDuration       time.Duration
	StopMaxShareOfMovingTime float64

	MaxHeadingRateDegPerSecond  float64
	MaxTiltRateDegPerSecond     float64
	MaxLogDistanceRatePerSecond float64
	MaxTargetSpeedInDistances   float64
	GaussianSigmaSeconds        float64

	SpeedWindowSeconds float64

	OverviewTiltDegrees        float64
	OverviewVerticalFOVDegrees float64
	OverviewMargin             float64
	OverviewMinDistanceFactor  float64

	MinFollowDuration time.Duration
	MinPhaseDuration  time.Duration

	MinTrackLengthMeters float64
	MaxTrackSpanMeters   float64

	AutoDurationBase      time.Duration
	AutoDurationPerSqrtKm time.Duration
	AutoDurationMin       time.Duration
	AutoDurationMax       time.Duration

	BaseDistanceMeters LevelValues
	LookAheadSeconds   LevelValues
	TiltDegrees        LevelValues
}

// SliceTuning holds the heuristic constants of the geo data slice (the fourth
// stage): how much terrain around the camera matters, the reference for
// choosing a level of detail and the size limit. Initial values, meant to be
// adjusted once rendering shows what the flight needs
// (specs/004-geo-data-slice/research.md, item 15). The composition root maps
// it to the domain's own SliceTuning.
type SliceTuning struct {
	MarginFactor          float64
	ReferenceHeightPixels float64
	TexelScreenRatio      float64
	EstimatedTileBytes    int64
	MaxSizeBytes          int64
}

// RenderTuning holds the heuristic constants of drawing a frame (the fifth
// stage). VerticalFOVDegrees is the same constant the camera plan and the level
// of detail assume (verticalFOVDegrees), so the three never disagree. Initial
// values (specs/005-frame-rendering/research.md, item 22). The composition root
// maps it to the domain's own RenderTuning.
type RenderTuning struct {
	VerticalFOVDegrees       float64
	MinCameraClearanceMeters float64
	MinTiltForTargetDegrees  float64
	TrailLiftMeters          float64
	DepthBiasMeters          float64
	DepthBiasRatio           float64
	TileCacheBytes           int64
	Workers                  int
}

// RenderDefaults is what a frame is drawn with when the user does not choose
// otherwise: the resolution of the images (1080 × 1920, vertical), the
// appearance of the trail, the marker and the background (008-frame-
// appearance), and the screen overlay configuration (009-frame-overlays):
// on by default, with the blocks named in OverlayBlocks — distance,
// elevation, speed and the elevation profile (015-overlay-redesign); time
// and gain are available but not on by default. Colors are
// hexadecimal RGB text ("#RRGGBB"); the composition root parses and
// validates them into domain.Appearance, and OverlayBlocks into
// domain.OverlayConfig.
type RenderDefaults struct {
	Width, Height int

	TrailColor        string
	TrailWidthRatio   float64
	MarkerColor       string
	MarkerRadiusRatio float64
	BackgroundColor   string

	OverlaysEnabled bool
	OverlayBlocks   []string
}

// VideoDefaults is what the video is made with when the user does not choose:
// the quality, medium, for publishing. It has the type of the levels the rest of
// the tool uses; the composition root maps it to the domain's own.
type VideoDefaults struct {
	Quality Level
}

// BuildStyle is the style of base map "geodata build" makes when the user
// does not choose one (018-geo-data-build): satellite imagery with streets
// and place names drawn over it (hybrid), the imagery alone (satellite), or
// streets over a shaded relief (map). It belongs to this package, not to
// the domain: the composition root maps it to domain.BuildStyle where it is
// needed.
type BuildStyle string

const (
	BuildStyleHybrid    BuildStyle = "hybrid"
	BuildStyleSatellite BuildStyle = "satellite"
	BuildStyleMap       BuildStyle = "map"
)

// LabelMode is whether "geodata build" draws place names on the base map it
// makes (018-geo-data-build). It belongs to this package, not to the
// domain: the composition root maps it to domain.LabelMode where it is
// needed.
type LabelMode string

const (
	LabelModePlaces LabelMode = "places"
	LabelModeNone   LabelMode = "none"
)

// ImagerySource is the satellite imagery "geodata build" builds the detail
// map from when the user does not choose one (021-cbers-imagery): Sentinel-2,
// the default, or CBERS-4A, the sharper 2 m imagery of the INPE archive. It
// belongs to this package, not to the domain: the composition root maps it
// to domain.ImagerySource where it is needed.
type ImagerySource string

const (
	ImagerySentinel ImagerySource = "sentinel"
	ImageryCBERS    ImagerySource = "cbers"
)

// PhotoMode is how photo cards meet the flight when the user does not
// choose otherwise (020-track-photos). The composition root maps it to the
// domain's own type.
type PhotoMode string

const (
	PhotoModeOverlay PhotoMode = "overlay"
	PhotoModePause   PhotoMode = "pause"
)

// PhotoDefaults are what track photos use when the user chooses nothing
// (020-track-photos): the card over the moving flight for 1.6 s, or a 2 s
// freeze in pause mode — the durations the prototypes validated.
type PhotoDefaults struct {
	Mode         PhotoMode
	CardSeconds  float64
	PauseSeconds float64
}

// BuildDefaults is what "geodata build" builds when the user does not choose
// otherwise (018-geo-data-build): a hybrid base map with place names, over
// the track's area expanded by MarginKilometers on every side, from a
// satellite scene with at most MaxCloudPercent of cloud cover. The
// composition root maps Style, Labels and Imagery to the domain's own types.
type BuildDefaults struct {
	Style            BuildStyle
	Labels           LabelMode
	Imagery          ImagerySource
	MarginKilometers float64
	MaxCloudPercent  float64
}

// verticalFOVDegrees is the vertical field of view of the camera: the camera
// plan frames its overview with it, the slice chooses its level of detail by it
// and drawing projects with it.
const verticalFOVDegrees = 45

// PlanDefaults are the camera plan parameters used when the user does not
// choose them: 30 frames per second, medium distance and tilt, and a vertical
// video (AspectWidth:AspectHeight, the same shape as RenderDefaults). There is
// no default duration: when the user gives none, it is computed from the track.
type PlanDefaults struct {
	FrameRate    float64
	Distance     Level
	Tilt         Level
	AspectWidth  int
	AspectHeight int
}

// Config holds the internal thresholds used by the track treatment pipeline
// (research.md items 7 and 9), plus the resolved locations Sobrevoo persists
// state to.
type Config struct {
	// MinPoints is the minimum number of points a track must have — both
	// before and after cleaning — to compute a summary (FR-006).
	MinPoints int

	// MaxPlausibleSpeedKmh is the maximum speed, in km/h, considered
	// physically plausible between two consecutive points for a running,
	// cycling or walking activity. Points implying a higher speed are
	// discarded as implausible jumps (FR-010).
	MaxPlausibleSpeedKmh float64

	// DefaultLevel is the simplification/smoothing level applied when the
	// user does not specify one explicitly (FR-016).
	DefaultLevel Level

	// RegistryPath is where the geo data registry is persisted: a single
	// JSON file at a fixed path — the same regardless of the current
	// working directory (FR-008) — under the user's home directory
	// (~/.sobrevoo/registry.json), independent of the host OS's own
	// configuration-directory convention (research.md item 5).
	RegistryPath string

	// DataDirectory is where "geodata build" writes the files it builds and
	// registers (~/.sobrevoo/data), and CacheDirectory where it keeps what
	// it downloads on the way (~/.sobrevoo/cache), so building again over
	// the same area does not download the same data twice
	// (018-geo-data-build). Neither is created here: the adapters that
	// write into them create them when first needed.
	DataDirectory  string
	CacheDirectory string

	// BuildDefaults is what "geodata build" builds when the user chooses
	// nothing.
	BuildDefaults BuildDefaults

	// PhotoDefaults are what track photos use when the user chooses
	// nothing.
	PhotoDefaults PhotoDefaults

	// CameraTuning holds the constants of camera planning.
	CameraTuning CameraTuning

	// SliceTuning holds the constants of the geo data slice.
	SliceTuning SliceTuning

	// PlanDefaults are the camera plan parameters used when the user does not
	// choose them. They are distinct from DefaultLevel, which is the
	// treatment level of the track.
	PlanDefaults PlanDefaults

	// RenderTuning holds the constants of drawing a frame, and RenderDefaults
	// the resolution used when the user chooses none.
	RenderTuning   RenderTuning
	RenderDefaults RenderDefaults

	// VideoDefaults are what the video is made with when the user chooses
	// nothing, and FFmpegBinary is the name of the video encoder program, looked
	// for on the PATH. There is no external source for it yet, but this is where
	// one would plug in (Constitution Principle VIII).
	VideoDefaults VideoDefaults
	FFmpegBinary  string
}

// Load returns Sobrevoo's configuration. It fails only when the user's home
// directory cannot be resolved (os.UserHomeDir()), which RegistryPath
// depends on.
func Load() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("resolving home directory: %w", err)
	}

	return Config{
		MinPoints:            2,
		MaxPlausibleSpeedKmh: 130,
		DefaultLevel:         LevelMedium,
		RegistryPath:         filepath.Join(home, registryDir, registryFileName),
		DataDirectory:        filepath.Join(home, registryDir, dataDirName),
		CacheDirectory:       filepath.Join(home, registryDir, cacheDirName),
		BuildDefaults:        BuildDefaults{Style: BuildStyleHybrid, Labels: LabelModePlaces, Imagery: ImagerySentinel, MarginKilometers: 6, MaxCloudPercent: 20},
		PhotoDefaults:        PhotoDefaults{Mode: PhotoModeOverlay, CardSeconds: 1.6, PauseSeconds: 2},
		CameraTuning:         cameraTuning(),
		SliceTuning:          sliceTuning(),
		PlanDefaults:         PlanDefaults{FrameRate: 30, Distance: LevelMedium, Tilt: LevelMedium, AspectWidth: 9, AspectHeight: 16},
		RenderTuning:         renderTuning(),
		RenderDefaults: RenderDefaults{
			Width: 1080, Height: 1920,
			TrailColor: "#FFB000", TrailWidthRatio: 0.005,
			MarkerColor: "#E5252A", MarkerRadiusRatio: 0.012,
			BackgroundColor: "#20262E",
			OverlaysEnabled: true,
			OverlayBlocks:   []string{"distance", "elevation", "speed", "profile"},
		},
		VideoDefaults: VideoDefaults{Quality: LevelMedium},
		FFmpegBinary:  "ffmpeg",
	}, nil
}

func cameraTuning() CameraTuning {
	return CameraTuning{
		OpeningFraction: 0.10,
		ClosingFraction: 0.10,

		StopSpeedMetersPerSecond: 0.5,
		StopMinDuration:          30 * time.Second,
		StopCappedDuration:       2 * time.Second,
		StopMaxShareOfMovingTime: 0.05,

		MaxHeadingRateDegPerSecond:  45,
		MaxTiltRateDegPerSecond:     30,
		MaxLogDistanceRatePerSecond: 1.5,
		MaxTargetSpeedInDistances:   1.0,
		GaussianSigmaSeconds:        0.5,

		SpeedWindowSeconds: 30,

		OverviewTiltDegrees:        60,
		OverviewVerticalFOVDegrees: verticalFOVDegrees,
		OverviewMargin:             1.2,
		OverviewMinDistanceFactor:  2,

		MinFollowDuration: 5 * time.Second,
		MinPhaseDuration:  2 * time.Second,

		MinTrackLengthMeters: 50,
		MaxTrackSpanMeters:   2_000_000,

		AutoDurationBase:      15 * time.Second,
		AutoDurationPerSqrtKm: 6 * time.Second,
		AutoDurationMin:       20 * time.Second,
		AutoDurationMax:       120 * time.Second,

		BaseDistanceMeters: LevelValues{Low: 300, Medium: 600, High: 1200},
		LookAheadSeconds:   LevelValues{Low: 2, Medium: 4, High: 8},
		TiltDegrees:        LevelValues{Low: 25, Medium: 45, High: 65},
	}
}

func sliceTuning() SliceTuning {
	return SliceTuning{
		MarginFactor:          1.0,
		ReferenceHeightPixels: 1920,
		TexelScreenRatio:      2.0,
		EstimatedTileBytes:    64 * 1024,
		// MaxSizeBytes was raised from 256 MiB to 1.5 GiB after real-world
		// use with a high-detail satellite base map at a close --distance:
		// the slice is an intermediate working file (tiles + elevation
		// samples at their native resolution), not the final video, which
		// stays a small fraction of it once encoded.
		MaxSizeBytes: 1536 * 1024 * 1024,
	}
}

func renderTuning() RenderTuning {
	return RenderTuning{
		VerticalFOVDegrees:       verticalFOVDegrees,
		MinCameraClearanceMeters: 2,
		MinTiltForTargetDegrees:  1,
		TrailLiftMeters:          0.3,
		DepthBiasMeters:          1,
		DepthBiasRatio:           0.002,
		TileCacheBytes:           256 * 1024 * 1024,
		Workers:                  runtime.NumCPU(),
	}
}
