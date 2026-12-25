package cli

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
)

func lbIdentities[T any](items []T, identity func(*T) command.Identity) []command.Identity {
	ids := make([]command.Identity, len(items))
	for i := range items {
		ids[i] = identity(&items[i])
	}
	return ids
}

func registerLBFlagCompletions(group *cobra.Command) {
	selectors := make(map[string]cobra.CompletionFunc)
	for _, noun := range group.Commands() {
		for _, cmd := range noun.Commands() {
			if cmd.Name() == "get" {
				selectors[noun.Name()] = cmd.ValidArgsFunction
			}
		}
	}
	for _, noun := range group.Commands() {
		for _, cmd := range noun.Commands() {
			for _, flag := range []string{"load-balancer", "cluster", "backend", "frontend"} {
				if cmd.Flags().Lookup(flag) == nil {
					continue
				}
				complete := selectors[flag]
				completeFlag := func(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
					if flag == "backend" && cmd.Flags().Changed("frontend") || flag == "frontend" && cmd.Flags().Changed("backend") {
						return cobra.NoFileCompletions(cmd, nil, prefix)
					}
					return complete(cmd, nil, prefix)
				}
				registerCompletion(cmd, flag, completeFlag)
			}
		}
	}
}

func lbDefaultBackendCompletion(opts *globalOptions, parent lbPayload[lbv1.Frontend], get func(context.Context, *cobra.Command, string) (lbv1.Frontend, error)) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, _ string) ([]command.Identity, error) {
		var frontend lbv1.Frontend
		var err error
		if cmd.Name() == "create" {
			err = parent(ctx, cmd, &frontend)
		} else if len(args) == 1 {
			frontend, err = get(ctx, cmd, args[0])
		}
		if err != nil || frontend.LoadBalancer == nil || frontend.LoadBalancer.Identifier == "" {
			return nil, err
		}
		return lbReferenceIdentities[lbv1.Backend, *lbv1.Backend](ctx, cmd, opts, lbv1.Backend{LoadBalancer: *frontend.LoadBalancer}, lbBackendIdentity)
	})
}

func lbListCompletion(complete cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		i := strings.LastIndexByte(prefix, ',') + 1
		values, directive := complete(cmd, args, prefix[i:])
		for j := range values {
			values[j] = prefix[:i] + values[j]
		}
		return values, directive
	}
}

func lbPartialCompletion(opts *globalOptions, list func(context.Context, *cobra.Command, *globalOptions) ([]command.Identity, error)) cobra.CompletionFunc {
	return lbListCompletion(command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		return list(ctx, cmd, opts)
	}))
}
