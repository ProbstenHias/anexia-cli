package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestConformance(t *testing.T) {
	isolate(t)
	root := cli.NewRootCommand(cli.Deps{})
	var visit func(*cobra.Command, []string)
	visit = func(cmd *cobra.Command, path []string) {
		for _, child := range cmd.Commands() {
			if !child.Hidden {
				visit(child, append(slices.Clone(path), child.Name()))
			}
		}
		if cmd == root || cmd.Hidden {
			return
		}
		t.Run(strings.Join(path, "/"), func(t *testing.T) {
			assert.NotEmpty(t, cmd.Short)
			assert.NotContains(t, cmd.Short, "\n")
			require.NotNil(t, cmd.Args)
			cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				assert.Nil(t, root.PersistentFlags().Lookup(f.Name), "shadows global --%s", f.Name)
				if f.Shorthand != "" {
					assert.Nil(t, root.PersistentFlags().ShorthandLookup(f.Shorthand), "shadows global -%s", f.Shorthand)
				}
			})
			local := slices.Contains([]string{"account", "config", "completion", "help", "login", "logout", "whoami", "version", "api"}, path[0])
			if !local {
				if !cmd.HasSubCommands() {
					assert.Contains(t, strings.Fields("list get create update delete add remove reserve import apply start stop restart upgrade rotate empty-and-delete"), cmd.Name())
				} else if slices.ContainsFunc(cmd.Commands(), func(child *cobra.Command) bool { return !child.HasSubCommands() && !child.Hidden }) {
					suffix := "s"
					if strings.HasSuffix(cmd.Name(), "s") || strings.HasSuffix(cmd.Name(), "x") {
						suffix = "es"
					}
					assert.Contains(t, cmd.Aliases, cmd.Name()+suffix)
				}
			}
			if path[0] == "help" {
				return
			}
			args := append(slices.Clone(path), "-o", "invalid-format")
			// Satisfy only positional counts so the global validator runs first.
			for n := 0; cmd.Args(cmd, make([]string, n)) != nil; n++ {
				require.Less(t, n, 8, "no accepted argument count")
				args = append(args, "placeholder")
			}
			_, _, err := run(t, args...)
			require.ErrorContains(t, err, "invalid output format")
			assert.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
		})
	}
	visit(root, nil)
}
