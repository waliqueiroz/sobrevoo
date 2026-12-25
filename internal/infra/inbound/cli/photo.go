package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// The photo flags shared by "fly", "render frame", "render all" and
// "video" (019-track-photos): same names, same values accepted, same
// defaults, wherever they appear. Overlay is the default mode — the card
// over the moving flight; pause freezes the flight at each photo.
const (
	photosUsage        = "Photos taken along the track: a directory of photos or a photo file, matched to the track by their EXIF time (repeatable)"
	photoModeUsage     = "How photo cards meet the flight: overlay (card over the moving flight) or pause (the flight freezes at each photo)"
	photoDurationUsage = "How long each photo card stays, in seconds (the pause length in pause mode)"
)

// photoFlags are the values of the three photo flags of one command.
type photoFlags struct {
	paths    []string
	mode     string
	duration string
	defaults domain.PhotoConfig
}

func addPhotoFlags(cmd *cobra.Command, flags *photoFlags, defaults domain.PhotoConfig) {
	flags.defaults = defaults
	cmd.Flags().StringArrayVar(&flags.paths, "photos", nil, photosUsage)
	cmd.Flags().StringVar(&flags.mode, "photo-mode", string(defaults.Mode), photoModeUsage)
	cmd.Flags().StringVar(&flags.duration, "photo-duration", "", photoDurationUsage)
}

// config reads the flags into a PhotoConfig: --photo-duration sets the
// card's time in overlay mode and the pause's length in pause mode; the
// other keeps its default.
func (f photoFlags) config(cmd *cobra.Command) (domain.PhotoConfig, error) {
	if len(f.paths) == 0 && (cmd.Flags().Changed("photo-mode") || cmd.Flags().Changed("photo-duration")) {
		return domain.PhotoConfig{}, newUsageError(fmt.Errorf("--photo-mode and --photo-duration require --photos"))
	}
	config := f.defaults
	mode, err := domain.ParsePhotoMode(f.mode)
	if err != nil {
		return domain.PhotoConfig{}, newUsageError(fmt.Errorf("--photo-mode %w", err))
	}
	config.Mode = mode
	if cmd.Flags().Changed("photo-duration") {
		seconds, err := parseFiniteNumber(f.duration)
		if err != nil {
			return domain.PhotoConfig{}, newUsageError(fmt.Errorf("--photo-duration: %w", err))
		}
		duration := time.Duration(seconds * float64(time.Second))
		if mode == domain.PhotoModePause {
			config.PauseDuration = duration
		} else {
			config.CardDuration = duration
		}
	}
	if err := config.Validate(); err != nil {
		return domain.PhotoConfig{}, newUsageError(err)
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
