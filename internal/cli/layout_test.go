package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTaskLayout(t *testing.T) {
	isolate(t)
	out, _, err := run(t, "--help")
	require.NoError(t, err)
	for _, name := range []string{"location", "vm", "vlan", "prefix", "address", "dns", "k8s", "resource", "tag", "service"} {
		require.Regexp(t, `(?m)^  `+name+`\s+`, out)
	}
	for _, name := range []string{"core", "vsphere", "network", "lb", "storage", "function", "api-gateway", "user", "permission-group"} {
		require.NotRegexp(t, `(?m)^  `+name+`\s+`, out)
	}
	out, _, err = run(t, "kubernetes", "kubeconfig", "--help")
	require.NoError(t, err)
	require.Contains(t, out, "anexia k8s kubeconfig")
}
