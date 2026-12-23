package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLBFrontendBindFlags(t *testing.T) {
	for _, tt := range []struct{ noun, parent string }{{"frontend", "load-balancer"}, {"bind", "frontend"}} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			out, _, err := run(t, "lb", tt.noun, "create", "--help")
			require.NoError(t, err)
			require.Contains(t, out, "--"+tt.parent)
		})
	}
}
