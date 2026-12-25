package cli_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

func TestCommandExamples(t *testing.T) {
	root := cli.NewRootCommand(cli.Deps{})
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		if cmd.Name() == "create" || cmd.Name() == "update" {
			if cmd.Example == "" {
				t.Errorf("%s: missing example", cmd.CommandPath())
			}
		}
		for line := range strings.SplitSeq(cmd.Example, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "anexia ") {
				t.Run(cmd.CommandPath(), func(t *testing.T) { checkExample(t, cmd.CommandPath(), line) })
			}
		}
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(root)
}

// Examples use literal words, single quotes and optional input redirection.
func checkExample(t *testing.T, path, line string) {
	t.Helper()
	word := regexp.MustCompile("^(?:[a-zA-Z0-9_./@,:=%+-]+|'[^']*')+")
	var args []string
	input := false
	for remaining := strings.TrimSpace(strings.TrimPrefix(line, "anexia")); remaining != ""; {
		if strings.HasPrefix(remaining, "< ") && !input {
			input = true
			remaining = strings.TrimSpace(remaining[1:])
			continue
		}
		token := word.FindString(remaining)
		require.NotEmpty(t, token, "unsupported shell syntax in %q", remaining)
		remaining = remaining[len(token):]
		require.True(t, remaining == "" || strings.HasPrefix(remaining, " "), "unquoted shell syntax in %q", line)
		remaining = strings.TrimSpace(remaining)
		if input {
			require.Empty(t, remaining, "input redirection must be last")
			break
		}
		args = append(args, strings.ReplaceAll(token, "'", ""))
	}
	root := cli.NewRootCommand(cli.Deps{})
	cmd, rest, err := root.Find(args)
	require.NoError(t, err)
	require.Equal(t, path, cmd.CommandPath())
	require.True(t, cmd.Runnable(), "%q does not resolve to a runnable command", line)
	require.NoError(t, cmd.ParseFlags(rest))
	require.NoError(t, cmd.ValidateArgs(cmd.Flags().Args()))
	require.NoError(t, cmd.ValidateRequiredFlags())
}
