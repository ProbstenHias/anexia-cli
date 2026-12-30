package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLBEmptyParentAndMissingName(t *testing.T) {
	isolate(t)
	for _, verb := range []string{"get", "update", "delete"} {
		_, _, err := run(t, "lb", "backend", verb, "0123456789abcdef0123456789abcdef", "--load-balancer=")
		require.ErrorContains(t, err, "--load-balancer must not be empty")
	}
	for _, noun := range []string{"acl", "rule"} {
		_, _, err := run(t, "lb", noun, "create")
		require.ErrorContains(t, err, `required flag(s)`)
		require.ErrorContains(t, err, `"name"`)
	}
}
