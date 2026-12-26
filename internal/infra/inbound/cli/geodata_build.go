package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// NewGeoDataBuildCommand creates the "geodata build" command, which exposes
// GeoDataService.Build (018-geo-data-build): the one command that goes to
// the network, downloading open data for the area around a track and
// registering the base map and elevation it builds from it. The defaults
// are what is built when the user chooses nothing: the style, the labels,
// the imagery of the detail map, the margin around the track in kilometers
// and the most cloud cover a satellite scene may have, in percent.
func NewGeoDataBuildCommand(
	geoDataService application.GeoDataService,
	defaultStyle domain.BuildStyle,
	defaultLabels domain.LabelMode,
	defaultImagery domain.ImagerySource,
	defaultMarginKilometers float64,
	defaultMaxCloudPercent float64,
	options ...RenderOption,
) *cobra.Command {
	settings := newRenderSettings(options)
	var nameFlag, styleFlag, onlyFlag, labelsFlag, imageryFlag string
	var marginFlag, maxCloudFlag float64
	var forceFlag bool

	cmd := &cobra.Command{
		Use:   "build <track-file>",
		Short: "Build and register a base map and elevation for a track, from open data",
		// See root.go: error presentation and exit codes are handled
		// entirely by the composition root.
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newUsageError(fmt.Errorf("accepts exactly one track file argument, received %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if nameFlag == "" {
				return newUsageError(fmt.Errorf("--name is required"))
			}

			// What counts as a valid request — style, target, labels,
			// margin, cloud cover — is the domain's rule, so an invalid
			// combination is refused by its constructor and reported as
			// such, not as a usage error of this adapter.
			request, err := domain.NewGeoDataBuildRequest(
				nameFlag,
				domain.BuildStyle(styleFlag),
				domain.BuildTarget(onlyFlag),
				domain.LabelMode(labelsFlag),
				domain.ImagerySource(imageryFlag),
				marginFlag*1000,
				maxCloudFlag,
				forceFlag,
			)
			if err != nil {
				return err
			}

			return runGeoDataBuild(cmd, geoDataService, args[0], request, settings)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return newUsageError(err) })

	cmd.Flags().StringVar(&nameFlag, "name", "", "Name to register the built base map under (required, must be unique); the elevation is registered as <name>-elevation")
	cmd.Flags().StringVar(&styleFlag, "style", string(defaultStyle), "Style of the base map: hybrid (satellite imagery with streets and place names), satellite (imagery alone) or map (streets over a shaded relief)")
	cmd.Flags().StringVar(&onlyFlag, "only", string(domain.BuildTargetBoth), "What to build: both, base-map or elevation")
	cmd.Flags().StringVar(&labelsFlag, "labels", string(defaultLabels), "Place names on the base map: places or none")
	cmd.Flags().StringVar(&imageryFlag, "imagery", string(defaultImagery), "Satellite imagery of the detail map: sentinel (Sentinel-2, 10 m) or cbers (CBERS-4A, 2 m, within the extent the INPE archive declares, sparse archive; falls back to Sentinel-2 with a warning when no usable scene covers the area)")
	cmd.Flags().Float64Var(&marginFlag, "margin", defaultMarginKilometers, "Margin around the track's area to build for, in kilometers")
	cmd.Flags().Float64Var(&maxCloudFlag, "max-cloud", defaultMaxCloudPercent, "Most cloud cover a satellite scene may have, in percent")
	cmd.Flags().BoolVar(&forceFlag, "force", false, "Replace the registered sources and files of the same name, and build even where registered data already covers the area")

	return cmd
}

func runGeoDataBuild(cmd *cobra.Command, geoDataService application.GeoDataService, path string, request domain.GeoDataBuildRequest, settings renderSettings) error {
	// Build needs an io.Reader (same as TrackService.Inspect), so — same as
	// geodata_check.go — this adapter is the one that opens the track file;
	// a plain I/O error here (file missing, unreadable) falls through to
	// exit_code.go's generic fallback, exactly as it does for "check".
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	// Ctrl+C, or a request to stop, ends the build in an orderly way:
	// downloads and external tools are stopped, and whatever was already
	// built and registered stays registered.
	ctx, stop := interruptContext(commandContext(cmd))
	defer stop()

	printer := &geoDataBuildProgressPrinter{out: cmd.ErrOrStderr(), terminal: settings.isTerminal(cmd.ErrOrStderr())}
	summary, err := geoDataService.Build(ctx, file, request, printer.report)
	printer.finish()
	if err != nil {
		return err
	}

	fmt.Fprint(cmd.OutOrStdout(), formatGeoDataBuildSummary(summary))
	return nil
}

// geoDataBuildProgressPrinter announces each stage of a build on its own
// line, as the stage starts: a build goes through a handful of stages that
// can each take minutes (a download, an external tool), with the detail
// the service gives each one, when it gives one. A stage that moves a known
// amount of bytes — the download of an OpenStreetMap extract, the reading
// of it — also says how far it got, how fast and how long is left: on a
// terminal, one line rewritten as it goes; elsewhere (a log), a new line
// every tenth of the way, so it does not fill the file.
type geoDataBuildProgressPrinter struct {
	out      io.Writer
	terminal bool
	last     string

	// open is true while a terminal line of a transfer is being rewritten,
	// width its length, so a shorter line rewritten over it blanks the
	// rest.
	open  bool
	width int

	// transfer is the stage and detail of the transfer being reported, and
	// tenth how far it was last logged, for the lines written elsewhere.
	transfer string
	tenth    int
}

func (p *geoDataBuildProgressPrinter) report(progress domain.GeoDataBuildProgress) {
	line := capitalize(string(progress.Stage))
	if progress.Detail != "" {
		line += ": " + progress.Detail
	}
	if progress.HasTransfer {
		p.reportTransfer(line, progress.Transfer)
		return
	}
	p.finish()
	p.transfer = ""
	if line == p.last {
		return
	}
	p.last = line
	fmt.Fprintln(p.out, line)
}

func (p *geoDataBuildProgressPrinter) reportTransfer(line string, transfer domain.TransferProgress) {
	text := line + ": " + formatTransfer(transfer)
	if line != p.transfer {
		p.finish()
		p.transfer = line
		p.tenth = -1
	}
	p.last = line

	if p.terminal {
		padding := ""
		if len(text) < p.width {
			padding = strings.Repeat(" ", p.width-len(text))
		}
		fmt.Fprintf(p.out, "\r%s%s", text, padding)
		p.open = true
		p.width = len(text)
		return
	}
	tenth := 0
	if fraction, ok := transfer.Fraction(); ok {
		tenth = int(fraction * 10)
	}
	if tenth > p.tenth {
		p.tenth = tenth
		fmt.Fprintln(p.out, text)
	}
}

// finish ends the line a terminal was rewriting.
func (p *geoDataBuildProgressPrinter) finish() {
	if p.open {
		fmt.Fprintln(p.out)
		p.open = false
		p.width = 0
	}
}

// formatTransfer says how far a transfer got: what is done of the total,
// in percent, the average speed and how long the rest should take — or,
// with the total unknown, just what is done and the speed.
func formatTransfer(transfer domain.TransferProgress) string {
	speed := formatBytes(int64(transfer.BytesPerSecond())) + "/s"
	fraction, known := transfer.Fraction()
	if !known {
		return fmt.Sprintf("%s, %s", formatBytes(transfer.Done), speed)
	}
	text := fmt.Sprintf("%s of %s (%.0f%%), %s", formatBytes(transfer.Done), formatBytes(transfer.Total), 100*fraction, speed)
	if remaining, ok := transfer.Remaining(); ok && transfer.Done < transfer.Total {
		text += ", " + formatElapsed(remaining) + " left"
	}
	return text
}

// capitalize upper-cases the first letter of s, for a stage name that opens
// a line of progress.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// formatGeoDataBuildSummary renders a domain.GeoDataBuildSummary as the
// English, human-readable summary of a build: the area built for, the
// style and the satellite scene or scenes used when a base map was built,
// what was registered and where — the surroundings map of what the default
// flight sees beyond the margin included — and every warning the build
// raised. A
// build of only the elevation has no style to report.
func formatGeoDataBuildSummary(summary domain.GeoDataBuildSummary) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Area: %s\n", formatBoundingBox(summary.Area))
	if summary.HasBaseMap {
		fmt.Fprintf(&b, "Style: %s\n", summary.Style)
		fmt.Fprintf(&b, "Imagery: %s\n", summary.Imagery)
	}
	for _, scene := range summary.Scenes {
		cloud := fmt.Sprintf("%.1f%% cloud", scene.CloudCoverPercent)
		if scene.CloudCoverEstimated {
			cloud = fmt.Sprintf("about %.1f%% cloud, estimated", scene.CloudCoverPercent)
		}
		fmt.Fprintf(&b, "Scene: %s (%s, %s)\n", scene.ID, scene.Date.Format("2006-01-02"), cloud)
	}
	if summary.HasBaseMap {
		fmt.Fprintf(&b, "Base map registered as %q (%s), covering %s\n",
			summary.BaseMap.Name, summary.BaseMap.Path, formatBoundingBox(summary.BaseMap.BoundingBox))
	}
	if summary.HasSurroundings {
		if len(summary.SurroundingsScenes) > 0 {
			fmt.Fprintf(&b, "Surroundings imagery: %s\n", domain.SceneListing(summary.SurroundingsScenes))
		}
		fmt.Fprintf(&b, "Surroundings map registered as %q (%s), covering %s\n",
			summary.Surroundings.Name, summary.Surroundings.Path, formatBoundingBox(summary.Surroundings.BoundingBox))
	}
	if summary.HasElevation {
		fmt.Fprintf(&b, "Elevation registered as %q (%s), covering %s\n",
			summary.Elevation.Name, summary.Elevation.Path, formatBoundingBox(summary.Elevation.BoundingBox))
	}
	for _, warning := range summary.Warnings {
		fmt.Fprintf(&b, "Warning: %s\n", warning)
	}

	return b.String()
}
