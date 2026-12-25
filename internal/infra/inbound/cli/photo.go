package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// The photo flags shared by "fly", "render frame" and "render all"
// (020-track-photos): same names, same values accepted, same defaults,
// wherever they appear. Overlay is the default mode — the card over the
// moving flight; pause freezes the flight at each photo. "video" has no
// photo flags: the frames say how many the set holds in their mark.
const (
	photosUsage         = "Photos taken along the track: a directory of photos or a photo file, matched to the track by their EXIF time (repeatable)"
	photoModeUsage      = "How photo cards meet the flight: overlay (card over the moving flight) or pause (the flight freezes at each photo)"
	photoDurationUsage  = "How long each photo card stays, in seconds (the pause length in pause mode)"
	photoTimeShiftUsage = "Correction for a camera clock that was off, added before matching only to photos whose EXIF time has no recorded offset and no GPS time stamp — anchored times are already absolute and stay untouched (for example +1h or --photo-time-shift=-90s)"
)

// photoFlags are the values of the photo flags of one command.
type photoFlags struct {
	paths     []string
	mode      string
	duration  string
	timeShift string
	defaults  domain.PhotoConfig
}

func addPhotoFlags(cmd *cobra.Command, flags *photoFlags, defaults domain.PhotoConfig) {
	flags.defaults = defaults
	cmd.Flags().StringArrayVar(&flags.paths, "photos", nil, photosUsage)
	cmd.Flags().StringVar(&flags.mode, "photo-mode", string(defaults.Mode), photoModeUsage)
	cmd.Flags().StringVar(&flags.duration, "photo-duration", "", photoDurationUsage)
	cmd.Flags().StringVar(&flags.timeShift, "photo-time-shift", "", photoTimeShiftUsage)
}

// config reads the flags into a PhotoConfig: --photo-duration sets the
// card's time in overlay mode and the pause's length in pause mode; the
// other keeps its default. An unknown mode or an invalid duration is the
// domain's ErrInvalidPhotoOptions (exit code 67), never a usage error:
// the contract promises the domain code for the values of these flags,
// and only adjusting photos that were not asked for is usage (code 2).
func (f photoFlags) config(cmd *cobra.Command) (domain.PhotoConfig, error) {
	if len(f.paths) == 0 && (cmd.Flags().Changed("photo-mode") || cmd.Flags().Changed("photo-duration") || cmd.Flags().Changed("photo-time-shift")) {
		return domain.PhotoConfig{}, newUsageError(fmt.Errorf("--photo-mode, --photo-duration and --photo-time-shift require --photos"))
	}
	config := f.defaults
	mode, err := domain.ParsePhotoMode(f.mode)
	if err != nil {
		return domain.PhotoConfig{}, fmt.Errorf("--photo-mode %w", err)
	}
	config.Mode = mode
	if cmd.Flags().Changed("photo-duration") {
		seconds, err := parseFiniteNumber(f.duration)
		if err != nil {
			return domain.PhotoConfig{}, fmt.Errorf("%w: --photo-duration: %v", domain.ErrInvalidPhotoOptions, err)
		}
		duration := secondsToDuration(seconds)
		if mode == domain.PhotoModePause {
			config.PauseDuration = duration
		} else {
			config.CardDuration = duration
		}
	}
	if cmd.Flags().Changed("photo-time-shift") {
		shift, err := time.ParseDuration(strings.TrimSpace(f.timeShift))
		if err != nil {
			return domain.PhotoConfig{}, fmt.Errorf("%w: --photo-time-shift %q: use a signed duration like +1h or -90s", domain.ErrInvalidPhotoOptions, f.timeShift)
		}
		config.TimeShift = shift
	}
	if err := config.Validate(); err != nil {
		return domain.PhotoConfig{}, err
	}
	return config, nil
}

// loadPhotos reads and places the flagged photos on plan, printing each
// warning to stderr — a photo left out is never silent.
func loadPhotos(cmd *cobra.Command, service application.PhotoService, plan domain.CameraPlan, flags photoFlags) (domain.PhotoSet, error) {
	config, err := flags.config(cmd)
	if err != nil {
		return domain.PhotoSet{}, err
	}
	set, warnings, err := service.Load(plan, flags.paths, config)
	printPhotoWarnings(cmd.ErrOrStderr(), warnings)
	if err != nil {
		return domain.PhotoSet{}, err
	}
	if !set.Empty() {
		fmt.Fprintf(cmd.ErrOrStderr(), "Photos: %s\n", domain.DescribePhotos(set))
	}
	return set, nil
}

func printPhotoWarnings(out io.Writer, warnings []domain.PhotoWarning) {
	for _, warning := range warnings {
		fmt.Fprintf(out, "warning: photo %s\n", warning)
	}
}
