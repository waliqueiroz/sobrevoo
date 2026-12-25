package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waliqueiroz/sobrevoo/internal/application"
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// NewCacheCommand creates the "cache" command, which groups the list/clear
// subcommands of the cache of what "geodata build" downloads
// (019-osm-extract-and-cleanup), the same way "geodata" groups the
// registry's.
func NewCacheCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "cache",
		Short: "Manage the cache of what geodata build downloads (OpenStreetMap extracts and the like)",
		// See root.go: error presentation and exit codes are handled
		// entirely by the composition root.
		SilenceErrors: true,
		SilenceUsage:  true,
	}
}

// NewCacheListCommand creates the "cache list" command, which exposes
// CacheService.List: what the cache holds and the size of each thing.
// cacheDirectory is only shown, so the user knows where the cache is.
func NewCacheListCommand(cacheService application.CacheService, cacheDirectory string) *cobra.Command {
	return &cobra.Command{
		Use:           "list",
		Short:         "Show what the cache holds and the size of each thing",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newUsageError(fmt.Errorf("accepts no arguments, received %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			listing, err := cacheService.List()
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), formatCacheListing(listing, cacheDirectory))
			return nil
		},
	}
}

// NewCacheClearCommand creates the "cache clear" command, which exposes
// CacheService.Clear: deletes everything the cache holds, only with
// explicit confirmation — never a prompt, the same as "geodata clear" —
// and never touching the registry or a registered file.
func NewCacheClearCommand(cacheService application.CacheService) *cobra.Command {
	var confirmFlag bool

	cmd := &cobra.Command{
		Use:           "clear",
		Short:         "Delete everything the cache holds, never touching the registry or a registered file",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newUsageError(fmt.Errorf("accepts no arguments, received %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			listing, err := cacheService.Clear(confirmFlag)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Cleared the cache: %s deleted, %s freed.\n",
				countFiles(listing.FileCount()), formatBytes(listing.TotalBytes()))
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return newUsageError(err) })

	cmd.Flags().BoolVar(&confirmFlag, "confirm", false, "Confirm deleting everything the cache holds (required; never a prompt)")

	return cmd
}

// formatCacheListing renders a domain.CacheListing as one line per entry —
// its kind, its name, its size and, when it is more than one, how many
// files — then the total.
func formatCacheListing(listing domain.CacheListing, cacheDirectory string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Cache: %s\n", cacheDirectory)
	if len(listing.Entries) == 0 {
		b.WriteString("The cache is empty.\n")
		return b.String()
	}
	for _, entry := range listing.Entries {
		line := fmt.Sprintf("%s: %s, %s", entry.Kind, entry.Name, formatBytes(entry.Bytes))
		if entry.Files > 1 {
			line += " (" + countFiles(entry.Files) + ")"
		}
		b.WriteString(line + "\n")
	}
	fmt.Fprintf(&b, "Total: %s in %s\n", formatBytes(listing.TotalBytes()), countFiles(listing.FileCount()))
	return b.String()
}

// countFiles is a number of files, in words.
func countFiles(count int) string {
	if count == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", count)
}
