package command_test

import (
	"context"
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/command"
)

func TestCompletionResolutionRejectsTruncatedParent(t *testing.T) {
	t.Parallel()
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	const id = "00000000000000000000000000000001"
	suggest := command.CompleteIdentities(func(ctx context.Context, _ *cobra.Command, _ []string, input string) ([]command.Identity, error) {
		resolved, err := command.Resolve(ctx, "parent", input, func(ctx context.Context) ([]command.Identity, error) {
			return command.Walk(ctx, io.Discard, 0, func(_ context.Context, page, _ int) ([]command.Identity, error) {
				if page == 1 {
					return []command.Identity{{Name: "parent", ID: id}}, nil
				}
				return []command.Identity{{Name: "unrelated", ID: "other"}}, nil
			})
		})
		if err != nil {
			return nil, err
		}
		if input == "parent" {
			return []command.Identity{{Name: input, ID: resolved}}, nil
		}
		return []command.Identity{{ID: resolved}}, nil
	})
	got, _ := suggest(cmd, nil, "parent")
	require.Empty(t, got)
	got, _ = suggest(cmd, nil, id)
	require.Equal(t, []string{id}, got)
}
