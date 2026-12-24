package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Build metadata, overridden at link time via -ldflags -X.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// resolveVersion falls back to the module version, because go install does not
// apply the release ldflags.
func resolveVersion(linked string, info *debug.BuildInfo) string {
	if linked != "dev" || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return linked
	}

	return info.Main.Version
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the anexia version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, _ := debug.ReadBuildInfo()
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "anexia %s (commit %s, built %s)\n", resolveVersion(version, info), commit, date)

			return err
		},
	}
}
