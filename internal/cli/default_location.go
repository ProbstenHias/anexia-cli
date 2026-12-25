package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func (g *globalOptions) requirePlacementLocation(cmd *cobra.Command) {
	cmd.Flags().Lookup("location").Usage += " (required unless ANEXIA_LOCATION or config set location supplies it)"
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := g.applyPlacementLocation(cmd); err != nil {
			return err
		}
		return run(cmd, args)
	}
}

func (g *globalOptions) applyPlacementLocation(cmd *cobra.Command) error {
	flags := cmd.Flags()
	if flags.Changed("location") {
		if strings.TrimSpace(flags.Lookup("location").Value.String()) == "" {
			return errmap.Usagef("--location must not be empty")
		}
		return nil
	}
	location := os.Getenv("ANEXIA_LOCATION")
	if strings.TrimSpace(location) == "" {
		cfg, err := config.Load(g.configPath)
		if err != nil {
			return err
		}
		selected := explicitAccount(cmd)
		if env := os.Getenv("ANEXIA_ACCOUNT"); selected == nil && env != "" {
			selected = &env
		}
		_, account, err := cfg.StoredAccount(selected)
		if err != nil {
			return err
		}
		location = account.Location
	}
	if strings.TrimSpace(location) == "" {
		return errmap.Usagef("--location is required; pass it, set ANEXIA_LOCATION, or run 'anexia config set location <value>'")
	}
	if err := flags.Set("location", location); err != nil {
		return err
	}
	_, err := fmt.Fprintf(cmd.ErrOrStderr(), "using default location %q\n", location)
	return err
}
