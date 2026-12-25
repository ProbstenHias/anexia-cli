package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type accountRow struct {
	Name           string `json:"name" yaml:"name"`
	Active         bool   `json:"active" yaml:"active"`
	config.Account `yaml:",inline"`
}

func accountListColumns() []string { return []string{"name", "active", "token", "api_base_url"} }

func newAccountCommand(opts *globalOptions) *cobra.Command {
	return resource.Noun("account", "accounts", "Manage saved Anexia accounts",
		output.Selectable(&cobra.Command{Use: "list", Short: "List saved accounts", Args: cobra.NoArgs, RunE: opts.listAccounts}, false, accountListColumns()...),
		&cobra.Command{Use: "use <name>", Short: "Set the active account", Args: cobra.ExactArgs(1), ValidArgsFunction: firstCompletion(opts.completeAccounts), RunE: opts.useAccount},
		&cobra.Command{Use: "remove <name>", Short: "Remove a saved account", Args: cobra.ExactArgs(1), ValidArgsFunction: firstCompletion(opts.completeAccounts), RunE: opts.removeAccount},
	)
}

func (g *globalOptions) completeAccounts(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	cfg, err := config.Load(g.configPath)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return command.CompleteValues(cfg.AccountNames()...)(cmd, args, prefix)
}

func (g *globalOptions) listAccounts(cmd *cobra.Command, _ []string) error {
	cfg, err := config.Load(g.configPath)
	if err != nil {
		return err
	}
	w, err := g.Writer(cmd.OutOrStdout())
	if err != nil {
		return err
	}
	cfg = cfg.Redacted()
	var accounts []accountRow
	for _, name := range cfg.AccountNames() {
		a, err := cfg.Account(name)
		if err != nil {
			return err
		}
		accounts = append(accounts, accountRow{Name: name, Active: name == cfg.ActiveName(), Account: a})
	}
	if w.Format().Structured() {
		return w.Object(accounts)
	}
	rows := make([][]string, 0, len(accounts))
	for _, a := range accounts {
		rows = append(rows, []string{a.Name, strconv.FormatBool(a.Active), a.Token, a.APIBaseURL})
	}
	return w.Table(accountListColumns(), rows)
}

func (g *globalOptions) useAccount(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load(g.configPath)
	if err != nil {
		return err
	}
	if err := cfg.UseAccount(args[0]); err != nil {
		return err
	}
	if err := config.Save(g.configPath, cfg); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "active account: %s\n", cfg.ActiveName())
	return err
}

func (g *globalOptions) removeAccount(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load(g.configPath)
	if err != nil {
		return err
	}
	name := args[0]
	account, err := cfg.Account(name)
	if err != nil {
		return err
	}
	if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("remove account %q", name), g.assumeYes); err != nil {
		return err
	}
	if err := g.deleteKeychain(name, account.TokenKeychain); err != nil {
		return err
	}
	wasActive := name == cfg.ActiveName()
	cfg.RemoveAccount(name)
	if err := config.Save(g.configPath, cfg); err != nil {
		return err
	}
	if wasActive {
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed settings for %q; active account: %s\n", name, cfg.ActiveName())
	} else {
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed settings for %q\n", name)
	}
	return err
}
