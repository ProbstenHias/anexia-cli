package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
)

func newConfigCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and modify the anexia config file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newConfigPathCommand(opts),
		newConfigSetCommand(opts),
		newConfigGetCommand(opts),
		newConfigViewCommand(opts),
	)

	return cmd
}

func newConfigPathCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the config file path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := config.Path(opts.configPath)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)

			return err
		},
	}
}

func newConfigSetCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a config value",
		Long:  "Set a config value. Valid keys are " + strings.Join(config.Keys, ", ") + ".",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: positionalCompletions(command.CompleteValues(config.Keys...), func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
			if args[0] == "location" {
				return locationCompletion(opts)(cmd, args, prefix)
			}
			return cobra.NoFileCompletions(cmd, args, prefix)
		}),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.Path(opts.configPath)
			if err != nil {
				return err
			}

			cfg, err := config.Load(path)
			if err != nil {
				return err
			}

			selected := explicitAccount(cmd)
			var name, previous string
			if args[0] == "token" {
				accountName, account, err := cfg.StoredAccount(selected)
				if err != nil {
					return err
				}
				name, previous = accountName, account.TokenKeychain
			}
			if err := cfg.SetForAccount(args[0], args[1], selected); err != nil {
				return configUsage(err)
			}

			if err := config.Save(path, cfg); err != nil {
				return err
			}

			opts.warnKeychainCleanup(name, previous)
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "set %s in %s\n", args[0], path)

			return err
		},
	}
}

func newConfigGetCommand(opts *globalOptions) *cobra.Command {
	columns := []string{"key", "value"}
	cmd := &cobra.Command{
		Use:               "get <key>",
		Short:             "Print a config value, with the token masked",
		Long:              "Print a config value. Valid keys are " + strings.Join(config.Keys, ", ") + ". The token is masked.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: firstCompletion(command.CompleteValues(config.Keys...)),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(opts.configPath)
			if err != nil {
				return err
			}

			value, err := cfg.GetForAccount(args[0], explicitAccount(cmd))
			if err != nil {
				return configUsage(err)
			}

			if cmd.Flags().Changed("query") || cmd.Flags().Changed("columns") {
				w, err := opts.Writer(cmd.OutOrStdout())
				if err != nil {
					return err
				}
				if w.Format().Structured() {
					return w.Object(map[string]string{"key": args[0], "value": value})
				}
				return w.Table(columns, [][]string{{args[0], value}})
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), value)

			return err
		},
	}
	return output.Selectable(cmd, false, columns...)
}

func newConfigViewCommand(opts *globalOptions) *cobra.Command {
	columns := []string{"key", "value"}
	cmd := &cobra.Command{
		Use:   "view",
		Short: "Show the stored config with the token masked",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(opts.configPath)
			if err != nil {
				return err
			}

			w, err := opts.Writer(cmd.OutOrStdout())
			if err != nil {
				return err
			}

			redacted := cfg.Redacted()

			if w.Format().Structured() {
				values := map[string]any{"token": redacted.Token, "api_base_url": redacted.APIBaseURL}
				if redacted.Location != "" {
					values["location"] = redacted.Location
				}
				if len(redacted.Accounts) > 0 {
					values["accounts"] = redacted.Accounts
				}
				if redacted.ActiveAccount != "" || len(redacted.Accounts) > 0 {
					values["active_account"] = redacted.ActiveName()
				}
				return w.Object(values)
			}

			rows := [][]string{{"token", redacted.Token}, {"api_base_url", redacted.APIBaseURL}}
			if redacted.Location != "" {
				rows = append(rows, []string{"location", redacted.Location})
			}
			if redacted.ActiveAccount != "" || len(redacted.Accounts) > 0 {
				rows = append(rows, []string{"active_account", redacted.ActiveName()})
			}
			for _, name := range redacted.AccountNames() {
				if a, ok := redacted.Accounts[name]; ok {
					rows = append(rows, []string{"accounts." + name + ".token", a.Token}, []string{"accounts." + name + ".api_base_url", a.APIBaseURL})
					if a.Location != "" {
						rows = append(rows, []string{"accounts." + name + ".location", a.Location})
					}
				}
			}
			return w.Table(columns, rows)
		},
	}
	return output.Selectable(cmd, false, columns...)
}

func explicitAccount(cmd *cobra.Command) *string {
	if !cmd.Flags().Changed("account") {
		return nil
	}
	return new(cmd.Flags().Lookup("account").Value.String())
}

func configUsage(err error) error {
	if errors.Is(err, errmap.ErrUsage) {
		return err
	}
	return errmap.Usage(err)
}
