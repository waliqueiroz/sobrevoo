package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// NewGeoDataRemoveCommand creates the "geodata remove" command, which
// exposes GeoDataService.Remove (FR-011, FR-012): the file stays unless
// --delete-files asks to delete it too (019-osm-extract-and-cleanup).
func NewGeoDataRemoveCommand(geoDataService application.GeoDataService) *cobra.Command {
	var deleteFileFlag bool

	cmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a registered geo data source, and optionally the file geodata build wrote for it",
		// See root.go: error presentation and exit codes are handled
		// entirely by the composition root.
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newUsageError(fmt.Errorf("accepts exactly one name argument, received %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGeoDataRemove(cmd, geoDataService, args[0], deleteFileFlag)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return newUsageError(err) })

	cmd.Flags().BoolVar(&deleteFileFlag, "delete-files", false, deleteFilesUsage)

	return cmd
}

func runGeoDataRemove(cmd *cobra.Command, geoDataService application.GeoDataService, name string, deleteFile bool) error {
	removal, err := geoDataService.Remove(name, deleteFile)
	if err != nil {
		return err
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Removed %q.\n", name)
	if deleteFile {
		fmt.Fprint(cmd.OutOrStdout(), formatFileRemovals([]domain.SourceRemoval{removal}))
	}

	return nil
}

// deleteFilesUsage is the help of --delete-files, the same on "remove" and
// "clear".
const deleteFilesUsage = "Also delete the data files, but only those geodata build wrote inside the data directory and no other registered source uses; any other file is kept, and the summary says why"

// formatFileRemovals says, for each removed source, whether its file was
// deleted or why it was kept.
func formatFileRemovals(removals []domain.SourceRemoval) string {
	var b strings.Builder
	for _, removal := range removals {
		switch {
		case removal.FileDeleted:
			fmt.Fprintf(&b, "Deleted %s\n", removal.Source.Path)
		case removal.FileKept != "":
			fmt.Fprintf(&b, "Kept %s (%q): %s\n", removal.Source.Path, removal.Source.Name, removal.FileKept)
		}
	}
	return b.String()
}
