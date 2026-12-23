package cli

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestSDKInvalidExplicitBaseURL(t *testing.T) {
	root := NewRootCommand(Deps{})
	flags := root.PersistentFlags()
	require.NoError(t, flags.Set("config", filepath.Join(t.TempDir(), "config.yaml")))
	require.NoError(t, flags.Set("token", "test-token"))
	require.NoError(t, flags.Set("api-base-url", "not-a-url"))
	_, err := (&globalOptions{}).SDK(flags)
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "--api-base-url")
}
