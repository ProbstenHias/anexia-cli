package cli

import (
	"context"

	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
)

func newAccountCommands(opts *globalOptions) []*cobra.Command {
	return []*cobra.Command{
		newAccountUserCommand(opts),
		newAccountGroupCommand(opts),
	}
}

func resolveAccountGroup(ctx context.Context, cmd *cobra.Command, a core.PermissionGroupAPI, input string) (string, error) {
	return command.Resolve(ctx, "permission group", input, func(ctx context.Context) ([]command.Identity, error) {
		groups, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(a.ListPageFetcher(core.PermissionGroupListParams{})))
		items := make([]command.Identity, 0, len(groups))
		for _, group := range groups {
			items = append(items, command.Identity{ID: group.Identifier, Name: group.Name})
		}
		return items, err
	})
}
