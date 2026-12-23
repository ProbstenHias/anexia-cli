package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/vsphere/powercontrol"

	"github.com/ProbstenHias/anexia-cli/internal/confirm"
)

func newVMPower(opts *globalOptions, verb, help string, graceful, hard powercontrol.Request) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use: verb + " <name-or-id>", Short: help, Args: cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := opts.Context(cmd.Context())
			id, err := vmPath(ctx, cmd, opts, args[0])
			cancel()
			if err != nil {
				return opts.Fail(fmt.Errorf("resolving VM %q: %w", args[0], err))
			}
			request := graceful
			if force {
				if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Force %s of VM %q?", verb, args[0]), opts.AssumeYes()); err != nil {
					return err
				}
				request = hard
			}
			c, err := opts.Client(cmd.Flags())
			if err != nil {
				return err
			}
			ctx, cancel = opts.Context(cmd.Context())
			defer cancel()
			if _, err := powercontrol.NewAPI(c).Set(ctx, id, request); err != nil {
				return opts.Fail(fmt.Errorf("requesting %s for VM %q: %w", verb, args[0], err))
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "started %s for VM %q\n", verb, args[0])
			return err
		},
	}
	if hard != "" {
		cmd.Flags().BoolVar(&force, "force", false, "bypass guest shutdown (confirmation required)")
	}
	return cmd
}
