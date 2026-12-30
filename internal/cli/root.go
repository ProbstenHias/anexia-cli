// Package cli defines the anexia command tree.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/anexia/go-anxsdk"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/client"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
)

// Keychain stores tokens by an opaque entry key.
type Keychain interface {
	Get(key string) (string, error)
	Set(key, token string) error
	Delete(key string) error
	Cleanup(key string) error
}

// Deps holds the output streams and token storage used by the command tree.
type Deps struct {
	Keychain Keychain
	Stdout   io.Writer
	Stderr   io.Writer
}

func (d Deps) stdout() io.Writer {
	if d.Stdout != nil {
		return d.Stdout
	}

	return os.Stdout
}

func (d Deps) stderr() io.Writer {
	if d.Stderr != nil {
		return d.Stderr
	}

	return os.Stderr
}

// globalOptions holds the values of the persistent flags and implements the
// resource.Env interface the generated commands run against.
type globalOptions struct {
	keychainTokens map[string]string
	keychain       Keychain
	debug          bool
	version        string
	notices        io.Writer
	configPath     string
	outputFormat   string
	noHeaders      bool
	query          string
	columns        string
	selection      output.Selection
	assumeYes      bool
	timeout        time.Duration
	completing     bool
}

const requestTimeoutAnnotation = "anexia.request-timeout"

// withRequestTimeout sets a default for a command and its descendants.
func withRequestTimeout(cmd *cobra.Command, timeout time.Duration) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}
	cmd.Annotations[requestTimeoutAnnotation] = timeout.String()
	if cmd.Long == "" {
		cmd.Long = cmd.Short
	}
	cmd.Long += "\n\nDefault request timeout for this command and its subcommands: " + timeout.String() + "."
	return cmd
}

func requestTimeout(cmd *cobra.Command, fallback time.Duration) time.Duration {
	if cmd.Flags().Changed("timeout") {
		return fallback
	}
	for c := cmd; c != nil; c = c.Parent() {
		if timeout, err := time.ParseDuration(c.Annotations[requestTimeoutAnnotation]); err == nil {
			return timeout
		}
	}
	return fallback
}

// resolve layers the config file, the environment, and any changed flags.
func (g *globalOptions) resolve(flags *pflag.FlagSet) (config.Config, error) {
	return config.Resolve(g.configPath, flags, nil)
}

// options turns the resolved configuration into client options.
func (g *globalOptions) options(flags *pflag.FlagSet) (anx.Options, error) {
	cfg, err := g.resolve(flags)
	if err != nil {
		return anx.Options{}, err
	}

	if cfg.TokenKeychain != "" {
		if g.completing {
			return anx.Options{}, anx.ErrNoToken
		}
		cfg.Token, err = g.readKeychain(cfg.KeychainAccount, cfg.TokenKeychain)
		if err != nil {
			return anx.Options{}, err
		}
	}
	return g.engineOptions(cfg.Token, cfg.APIBaseURL), nil
}

func (g *globalOptions) engineOptions(token, baseURL string) anx.Options {
	return anx.Options{Token: token, BaseURL: baseURL, Timeout: g.timeout, Version: g.version, Debug: g.debug && !g.completing, Notices: g.notices}
}

// Writer builds an output writer for the requested format.
func (g *globalOptions) Writer(out io.Writer) (*output.Writer, error) {
	f, err := output.ParseFormat(g.outputFormat)
	if err != nil {
		// An unsupported --output is a flag mistake, not a failed request.
		return nil, errmap.Usage(err)
	}

	w := output.NewWriter(out, f)
	w.SetNoHeaders(g.noHeaders)
	w.SetSelection(g.selection)

	return w, nil
}

// Client builds the legacy Anexia client.
func (g *globalOptions) Client(flags *pflag.FlagSet) (client.Client, error) {
	opts, err := g.options(flags)
	if err != nil {
		return nil, err
	}

	c, err := anx.NewClient(opts)

	return c, explicitBaseURLError(flags, err)
}

// SDK builds the go-anxsdk client.
func (g *globalOptions) SDK(flags *pflag.FlagSet) (*anxsdk.Client, error) {
	opts, err := g.options(flags)
	if err != nil {
		return nil, err
	}
	c, err := anx.NewSDK(opts)
	return c, explicitBaseURLError(flags, err)
}

// API builds the generic Anexia client.
func (g *globalOptions) API(flags *pflag.FlagSet) (api.API, error) {
	opts, err := g.options(flags)
	if err != nil {
		return nil, err
	}

	a, err := anx.NewAPI(opts)

	return a, explicitBaseURLError(flags, err)
}

// explicitBaseURLError classifies a malformed value passed directly as a flag
// as usage. The same error from a stored config remains a config failure.
func explicitBaseURLError(flags *pflag.FlagSet, err error) error {
	if err != nil && flags.Changed("api-base-url") && errors.Is(err, client.ErrInvalidBaseURL) {
		value, _ := flags.GetString("api-base-url")

		return errmap.Usagef("invalid --api-base-url %q: %v", value, err)
	}

	return err
}

// Context derives a cancelable command context; clients bound each request.
func (g *globalOptions) Context(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}

// validate rejects global flag values that cannot lead anywhere. Commands call
// it before contacting the Engine.
func (g *globalOptions) validate() error {
	if g.timeout <= 0 {
		return errmap.Usagef("--timeout %s must be greater than zero", g.timeout)
	}

	// Checked here rather than only where a writer gets built, so a command
	// that prints no object still rejects a format it cannot honor instead
	// of appearing to accept one.
	if _, err := output.ParseFormat(g.outputFormat); err != nil {
		return errmap.Usage(err)
	}

	return nil
}

// AssumeYes reports whether --yes was passed.
func (g *globalOptions) AssumeYes() bool {
	return g.assumeYes
}

// Fail augments a deadline error with actionable advice.
func (g *globalOptions) Fail(err error) error {
	if errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, command.ErrWaitTimeout) {
		return fmt.Errorf("%w (timeout was %s, raise it with --timeout)", err, g.timeout)
	}

	return err
}

// NewRootCommand builds the anexia command tree.
func NewRootCommand(d Deps) *cobra.Command {
	info, _ := debug.ReadBuildInfo()
	opts := &globalOptions{version: resolveVersion(version, info), notices: d.stderr(), keychain: d.Keychain}

	root := &cobra.Command{
		Use:   "anexia",
		Short: "Command-line interface for the Anexia Engine API",
		// Errors are reported by main, so cobra must not add usage noise.
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		// Only root defines this, so cobra runs it for every command in the
		// tree and global flag values are checked exactly once.
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			opts.keychainTokens = nil
			if cmd.Name() == cobra.ShellCompRequestCmd {
				opts.completing = true
				opts.notices = io.Discard
				cmd.Root().SetErr(io.Discard)
				return nil
			}
			if cmd.Name() != "login" && cmd.Flags().Changed("token") && cmd.Flags().Changed("account") {
				return errmap.Usagef("--token and --account cannot be used together except with login")
			}
			opts.timeout = requestTimeout(cmd, opts.timeout)
			if err := opts.validate(); err != nil {
				return err
			}
			opts.selection = output.Selection{}
			if !cmd.Flags().Changed("query") && !cmd.Flags().Changed("columns") {
				return nil
			}
			f := output.Format(opts.outputFormat)
			selection, err := output.Select(cmd, f, opts.query, opts.columns)
			opts.selection = selection
			return errmap.Usage(err)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	// Bad flags and bad argument counts are the user's mistake, so they get
	// the usage exit code instead of the generic failure one. Cobra reports
	// both without a way to classify them, so they are marked here, in the
	// one place every command inherits from.
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return errmap.Usage(err)
	})

	root.SetOut(d.stdout())
	root.SetErr(d.stderr())

	flags := root.PersistentFlags()
	flags.StringVar(&opts.configPath, "config", "", "path to the config file")
	flags.BoolVar(&opts.debug, "debug", false, "log API request attempts to stderr")
	flags.String("token", "", "Anexia API token")
	flags.String("account", "", "Anexia account for this command")
	flags.String("api-base-url", "", "Anexia Engine base URL")
	flags.StringVarP(&opts.outputFormat, "output", "o", string(output.FormatTable), "output format: "+output.FormatNames())
	flags.StringVar(&opts.query, "query", "", "jq expression for json or yaml output")
	flags.StringVar(&opts.columns, "columns", "", "comma-separated columns for table or tsv output")
	flags.BoolVar(&opts.noHeaders, "no-headers", false, "omit the header row in table and tsv output")
	flags.BoolVarP(&opts.assumeYes, "yes", "y", false, "skip confirmation prompts")
	flags.DurationVar(&opts.timeout, "timeout", 30*time.Second, "timeout per API request (default 30s unless the command sets a longer default)")
	flags.Lookup("timeout").DefValue = "0s"
	values := make([]string, 0, len(output.Formats))
	for _, format := range output.Formats {
		values = append(values, string(format))
	}
	registerCompletion(root, "account", opts.completeAccounts)
	registerCompletion(root, "output", command.CompleteValues(values...))
	registerCompletion(root, "columns", output.CompleteColumns)

	help := newHelpCommand(root)
	root.SetHelpCommand(help)
	addGroup(root, "compute", "Compute:", newLocationCommand(opts), newVMCommand(opts), newK8sCommand(opts), newFunctionCommand(opts))
	addGroup(root, "network", "Networking:", append(newNetworkCommands(opts), newDNSCommand(opts), newLBCommand(opts), newAPIGatewayCommand(opts))...)
	addGroup(root, "inventory", "Inventory and accounts:", append(newInventoryCommands(opts), newAccountCommands(opts)...)...)
	addGroup(root, "storage", "Storage:", newStorageCommand(opts))
	addGroup(root, "local", "Local setup:", newLoginCommand(opts), newLogoutCommand(opts), newWhoamiCommand(opts), newAccountCommand(opts), newConfigCommand(opts), newRawAPICommand(opts), newVersionCommand(), newCompletionCommand(root), help)

	registerCompletionDefaults(root)
	markUsageErrors(root)

	return root
}

func addGroup(root *cobra.Command, id, title string, commands ...*cobra.Command) {
	visible := false
	for _, cmd := range commands {
		if !cmd.Hidden {
			visible = true
			cmd.GroupID = id
		}
	}
	if visible {
		root.AddGroup(&cobra.Group{ID: id, Title: title})
	}
	root.AddCommand(commands...)
}

func newCompletionCommand(root *cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "completion",
		Short:             "Generate a shell completion script",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	generators := []struct {
		name string
		long string
		run  func(io.Writer, bool) error
	}{
		{name: "bash", long: `Generate a completion script for bash.

This script depends on the bash-completion package.
Load it in the current session with:

  source <(anexia completion bash)

Install it for future sessions under /etc/bash_completion.d/ on Linux or
$(brew --prefix)/etc/bash_completion.d/ on macOS.`, run: func(w io.Writer, descriptions bool) error {
			return root.GenBashCompletionV2(w, descriptions)
		}},
		{name: "zsh", long: `Generate a completion script for zsh.

Load it in the current session with:

  source <(anexia completion zsh)

Install it for future sessions in a directory on $fpath.`, run: func(w io.Writer, descriptions bool) error {
			if descriptions {
				return root.GenZshCompletion(w)
			}

			return root.GenZshCompletionNoDesc(w)
		}},
		{name: "fish", long: `Generate a completion script for fish.

Load it in the current session with:

  anexia completion fish | source

Install it for future sessions under ~/.config/fish/completions/.`, run: root.GenFishCompletion},
		{name: "powershell", long: `Generate a completion script for PowerShell.

Load it in the current session with:

  anexia completion powershell | Out-String | Invoke-Expression`, run: func(w io.Writer, descriptions bool) error {
			if descriptions {
				return root.GenPowerShellCompletionWithDesc(w)
			}

			return root.GenPowerShellCompletion(w)
		}},
	}
	for _, generator := range generators {
		noDescriptions := false
		shell := &cobra.Command{
			Use:                   generator.name,
			Short:                 "Generate completion for " + generator.name,
			Long:                  generator.long,
			Args:                  cobra.NoArgs,
			ValidArgsFunction:     cobra.NoFileCompletions,
			DisableFlagsInUseLine: true,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return generator.run(cmd.OutOrStdout(), !noDescriptions)
			},
		}
		shell.Flags().BoolVar(&noDescriptions, "no-descriptions", false, "disable completion descriptions")
		cmd.AddCommand(shell)
	}

	return cmd
}

func newHelpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		ValidArgsFunction: func(_ *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
			target, _, err := root.Find(args)
			if err != nil || target == nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			var completions []cobra.Completion
			for _, child := range target.Commands() {
				if (child.IsAvailableCommand() || child.Name() == "help") && strings.HasPrefix(child.Name(), toComplete) {
					completions = append(completions, cobra.CompletionWithDesc(child.Name(), child.Short))
				}
			}

			return completions, cobra.ShellCompDirectiveNoFileComp
		},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return nil
			}

			target, remaining, err := root.Find(args)
			if err != nil {
				return err
			}
			if len(remaining) > 0 {
				return fmt.Errorf("unknown command %q for %q", remaining[0], target.CommandPath())
			}

			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return root.Help()
			}

			target, _, _ := root.Find(args)

			return target.Help()
		},
	}
}

// markUsageErrors makes every argument validator in the tree report a usage
// error. Cobra's validators produce a good message but no way to classify it,
// and doing this once here beats wrapping 20 call sites that would drift.
func markUsageErrors(cmd *cobra.Command) {
	if validate := cmd.Args; validate != nil {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			err := validate(cmd, args)
			if err != nil && len(args) > 0 && cmd.HasSubCommands() && !cmd.DisableSuggestions {
				if cmd.SuggestionsMinimumDistance <= 0 {
					cmd.SuggestionsMinimumDistance = 2
				}
				if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
					err = fmt.Errorf("%w\nDid you mean: %s?", err, strings.Join(suggestions, ", "))
				}
			}
			return errmap.Usage(err)
		}
	}

	for _, child := range cmd.Commands() {
		markUsageErrors(child)
	}
}

// Execute runs the command tree.
func Execute(d Deps) error {
	return NewRootCommand(d).Execute()
}
