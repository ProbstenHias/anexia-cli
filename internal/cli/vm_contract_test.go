package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMRejectsEmptyNameFilter(t *testing.T) {
	isolate(t)
	_, _, err := run(t, "vm", "list", "--name=")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "--name")
}
