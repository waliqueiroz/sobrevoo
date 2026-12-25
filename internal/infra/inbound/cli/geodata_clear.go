package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
)

// NewGeoDataClearCommand creates the "geodata clear" command, which
// exposes GeoDataService.Clear (010-geo-data-source-control FR-001
// through FR-003): removes every registered source at once, only with
// explicit confirmation, and without touching a data file unless
// --delete-files asks to (019-osm-extract-and-cleanup).
func NewGeoDataClearCommand(geoDataService application.GeoDataService) *cobra.Command {
	var confirmFlag, deleteFilesFlag bool

	cmd := &cobra.Command{
		Use:   "clear",
		Short: "Remove every registered geo data source at once, and optionally the files geodata build wrote",
		// See root.go: error presentation and exit codes are handled
		// entirely by the composition root.
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newUsageError(fmt.Errorf("accepts no arguments, received %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGeoDataClear(cmd, geoDataService, confirmFlag, deleteFilesFlag)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return newUsageError(err) })

	cmd.Flags().BoolVar(&confirmFlag, "confirm", false, "Confirm removing every registered source (required; never a prompt)")
	cmd.Flags().BoolVar(&deleteFilesFlag, "delete-files", false, deleteFilesUsage)

	return cmd
}

func runGeoDataClear(cmd *cobra.Command, geoDataService application.GeoDataService, confirm, deleteFiles bool) error {
	removals, err := geoDataService.Clear(confirm, deleteFiles)
	if err != nil {
		if len(removals) > 0 {
			fmt.Fprint(cmd.OutOrStdout(), formatFileRemovals(removals))
		}
		return err
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Cleared the registry: %d entries removed.\n", len(removals))
	if deleteFiles {
		fmt.Fprint(cmd.OutOrStdout(), formatFileRemovals(removals))
	}

	return nil
}
