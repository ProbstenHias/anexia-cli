package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/output"
)

func newWhoamiCommand(opts *globalOptions) *cobra.Command {
	columns := []string{"name", "email", "organization", "identifier"}
	cmd := &cobra.Command{
		Use: "whoami", Short: "Show the identity of the current API token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			settings, err := opts.options(cmd.Flags())
			if err != nil {
				return err
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			identity, err := anx.Whoami(ctx, settings)
			if err != nil {
				return opts.Fail(explicitBaseURLError(cmd.Flags(), err))
			}
			w, err := opts.Writer(cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if w.Format().Structured() {
				return w.Object(identity)
			}
			name := strings.TrimSpace(identity.FirstName + " " + identity.LastName)
			return w.Table(columns, [][]string{{name, identity.Email, identity.OrganizationName, identity.Identifier}})
		},
	}
	return output.Selectable(cmd, false, columns...)
}

func newLogoutCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Remove the saved API token without revoking it at the Engine", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(opts.configPath)
			if err != nil {
				return err
			}
			selected := accountOverride(cmd, os.Getenv("ANEXIA_ACCOUNT"))
			name, a, err := cfg.StoredAccount(selected)
			if err != nil {
				return err
			}
			message := fmt.Sprintf("no saved API token for account %q", name)
			if a.Token != "" || a.TokenKeychain != "" {
				message = fmt.Sprintf("removed saved API token for account %q", name)
				previous := a.TokenKeychain
				a.Token, a.TokenKeychain = "", ""
				cfg.PutAccount(name, a)
				if err := config.Save(opts.configPath, cfg); err != nil {
					return err
				}
				if err := opts.deleteKeychain(opts.configPath, name, previous); err != nil {
					return err
				}
			}
			if os.Getenv("ANEXIA_TOKEN") != "" {
				message += "; ANEXIA_TOKEN is still set"
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), message)
			return err
		},
	}
}

func accountOverride(cmd *cobra.Command, env string) *string {
	if selected := explicitAccount(cmd); selected != nil {
		return selected
	}
	if env != "" {
		return &env
	}
	return nil
}
