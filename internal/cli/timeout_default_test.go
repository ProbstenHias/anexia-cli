package cli

import (
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestRequestTimeoutDefault(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want time.Duration
	}{
		{"inherited group default", []string{"resource", "list"}, 2 * time.Minute},
		{"explicit global value", []string{"--timeout=30s", "resource", "list"}, 30 * time.Second},
		{"unrelated command", []string{"version"}, 30 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := NewRootCommand(Deps{})
			group, _, err := root.Find([]string{"resource"})
			require.NoError(t, err)
			withRequestTimeout(group, 2*time.Minute)
			cmd, _, err := root.Find(tt.args)
			require.NoError(t, err)
			cmd.RunE = func(cmd *cobra.Command, _ []string) error {
				require.Equal(t, tt.want.String(), cmd.Flags().Lookup("timeout").Value.String())
				return nil
			}
			root.SetArgs(tt.args)
			require.NoError(t, root.ExecuteContext(t.Context()))
		})
	}
}
