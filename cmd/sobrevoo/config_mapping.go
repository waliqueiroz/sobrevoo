package main

import (
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/config"
)

// The configuration adapter has types of its own and does not know the domain
// (Constitution Principle VIII); the composition root is what maps them to
// the domain's types, where the core needs them.

func domainLevel(level config.Level) domain.Level {
	switch level {
	case config.LevelLow:
		return domain.LevelLow
	case config.LevelHigh:
		return domain.LevelHigh
	default:
		return domain.LevelMedium
	}
}

func domainLevelValues(values config.LevelValues) [3]float64 {
	var table [3]float64
	table[domain.LevelLow] = values.Low
	table[domain.LevelMedium] = values.Medium
	table[domain.LevelHigh] = values.High
	return table
}

func domainPlanParameters(defaults config.PlanDefaults, defaultLevel config.Level) domain.PlanParameters {
	return domain.PlanParameters{
		FrameRate:      defaults.FrameRate,
		Distance:       domainLevel(defaults.Distance),
		Tilt:           domainLevel(defaults.Tilt),
		Simplification: domainLevel(defaultLevel),
		Smoothing:      domainLevel(defaultLevel),
		Aspect:         domain.AspectRatio{Width: defaults.AspectWidth, Height: defaults.AspectHeight},
	}
}

func domainCameraTuning(t config.CameraTuning) domain.CameraTuning {
	return domain.CameraTuning{
		OpeningFraction: t.OpeningFraction,
		ClosingFraction: t.ClosingFraction,

		StopSpeedMetersPerSecond: t.StopSpeedMetersPerSecond,
		StopMinDuration:          t.StopMinDuration,
		StopCappedDuration:       t.StopCappedDuration,
		StopMaxShareOfMovingTime: t.StopMaxShareOfMovingTime,

		MaxHeadingRateDegPerSecond:  t.MaxHeadingRateDegPerSecond,
		MaxTiltRateDegPerSecond:     t.MaxTiltRateDegPerSecond,
		MaxLogDistanceRatePerSecond: t.MaxLogDistanceRatePerSecond,
		MaxTargetSpeedInDistances:   t.MaxTargetSpeedInDistances,
		GaussianSigmaSeconds:        t.GaussianSigmaSeconds,

		SpeedWindow: time.Duration(t.SpeedWindowSeconds * float64(time.Second)),

		OverviewTiltDegrees:        t.OverviewTiltDegrees,
		OverviewVerticalFOVDegrees: t.OverviewVerticalFOVDegrees,
		OverviewMargin:             t.OverviewMargin,
		OverviewMinDistanceFactor:  t.OverviewMinDistanceFactor,

		MinFollowDuration: t.MinFollowDuration,
		MinPhaseDuration:  t.MinPhaseDuration,

		MinTrackLengthMeters: t.MinTrackLengthMeters,
		MaxTrackSpanMeters:   t.MaxTrackSpanMeters,

		AutoDurationBase:      t.AutoDurationBase,
		AutoDurationPerSqrtKm: t.AutoDurationPerSqrtKm,
		AutoDurationMin:       t.AutoDurationMin,
		AutoDurationMax:       t.AutoDurationMax,

		BaseDistanceMeters: domainLevelValues(t.BaseDistanceMeters),
		LookAheadSeconds:   domainLevelValues(t.LookAheadSeconds),
		TiltDegrees:        domainLevelValues(t.TiltDegrees),
	}
}

func domainSliceTuning(t config.SliceTuning) domain.SliceTuning {
	return domain.SliceTuning{
		MarginFactor:          t.MarginFactor,
		ReferenceHeightPixels: t.ReferenceHeightPixels,
		TexelScreenRatio:      t.TexelScreenRatio,
		EstimatedTileBytes:    t.EstimatedTileBytes,
		MaxSizeBytes:          t.MaxSizeBytes,
	}
}

func domainRenderTuning(t config.RenderTuning) domain.RenderTuning {
	return domain.RenderTuning{
		VerticalFOVDegrees:       t.VerticalFOVDegrees,
		MinCameraClearanceMeters: t.MinCameraClearanceMeters,
		MinTiltForTargetDegrees:  t.MinTiltForTargetDegrees,
		TrailLiftMeters:          t.TrailLiftMeters,
		DepthBiasMeters:          t.DepthBiasMeters,
		DepthBiasRatio:           t.DepthBiasRatio,
		TileCacheBytes:           t.TileCacheBytes,
		Workers:                  t.Workers,
	}
}

// domainRenderResolution is the resolution of the images when the user
// chooses none, checked as any resolution is.
func domainRenderResolution(d config.RenderDefaults) (domain.Resolution, error) {
	return domain.NewResolution(d.Width, d.Height)
}

// domainAppearance is the appearance a frame is drawn with when the user
// chooses none, parsed and checked as any appearance is (008-frame-appearance).
func domainAppearance(d config.RenderDefaults) (domain.Appearance, error) {
	trailColor, err := domain.ParseColor(d.TrailColor)
	if err != nil {
		return domain.Appearance{}, err
	}
	markerColor, err := domain.ParseColor(d.MarkerColor)
	if err != nil {
		return domain.Appearance{}, err
	}
	backgroundColor, err := domain.ParseColor(d.BackgroundColor)
	if err != nil {
		return domain.Appearance{}, err
	}

	return domain.NewAppearance(trailColor, d.TrailWidthRatio, markerColor, d.MarkerRadiusRatio, backgroundColor)
}

// domainOverlayConfig is the screen overlay configuration a frame is drawn
// with when the user chooses none, parsed and checked as any overlay
// configuration is (009-frame-overlays).
func domainOverlayConfig(d config.RenderDefaults) (domain.OverlayConfig, error) {
	blocks := make([]domain.OverlayBlock, len(d.OverlayBlocks))
	for i, b := range d.OverlayBlocks {
		blocks[i] = domain.OverlayBlock(b)
	}
	return domain.NewOverlayConfig(d.OverlaysEnabled, blocks)
}

// domainBuildStyle is the style of base map "geodata build" makes when the
// user chooses none (018-geo-data-build).
func domainBuildStyle(style config.BuildStyle) domain.BuildStyle {
	switch style {
	case config.BuildStyleSatellite:
		return domain.BuildStyleSatellite
	case config.BuildStyleMap:
		return domain.BuildStyleMap
	default:
		return domain.BuildStyleHybrid
	}
}

// domainImagerySource is the imagery "geodata build" builds the detail map
// from when the user chooses none (021-cbers-imagery): Sentinel-2, unless
// the configuration says CBERS-4A.
func domainImagerySource(imagery config.ImagerySource) domain.ImagerySource {
	if imagery == config.ImageryCBERS {
		return domain.ImageryCBERS
	}
	return domain.ImagerySentinel
}

// domainLabelMode is whether "geodata build" draws place names on the base
// map it makes when the user chooses nothing (018-geo-data-build).
func domainLabelMode(labels config.LabelMode) domain.LabelMode {
	if labels == config.LabelModeNone {
		return domain.LabelModeNone
	}
	return domain.LabelModePlaces
}

// domainVideoQuality is the quality of the video the user gets when they choose
// none.
func domainVideoQuality(level config.Level) domain.VideoQuality {
	switch level {
	case config.LevelLow:
		return domain.VideoQualityLow
	case config.LevelHigh:
		return domain.VideoQualityHigh
	default:
		return domain.VideoQualityMedium
	}
}

// domainPhotoConfig is how track photos are shown when the user chooses
// nothing (020-track-photos).
func domainPhotoConfig(defaults config.PhotoDefaults) domain.PhotoConfig {
	mode := domain.PhotoModeOverlay
	if defaults.Mode == config.PhotoModePause {
		mode = domain.PhotoModePause
	}
	return domain.PhotoConfig{
		Mode:          mode,
		CardDuration:  time.Duration(defaults.CardSeconds * float64(time.Second)),
		PauseDuration: time.Duration(defaults.PauseSeconds * float64(time.Second)),
	}
}
