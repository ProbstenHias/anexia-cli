package cli_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestK8sKubeconfigMutations(t *testing.T) {
	for _, tt := range []struct {
		verb, trigger, input string
		declined             bool
	}{
		{verb: "rotate", trigger: "rotate_kubeconfig", input: "y\n"},
		{verb: "delete", trigger: "remove_kubeconfig", input: "y\n"},
		{verb: "delete", input: "n\n", declined: true},
	} {
		t.Run(tt.verb+tt.input[:1], func(t *testing.T) {
			isolate(t)
			const id = "11111111111111111111111111111111"
			srv, last := server(t, http.StatusOK, `{"identifier":"`+id+`","name":"demo"}`)
			stdout, stderr, err := runWithInput(t, tt.input, "k8s", "kubeconfig", tt.verb, id, "--token", "tok", "--api-base-url", srv.URL)
			require.Empty(t, stdout)
			require.Contains(t, stderr, `"demo" (`+id+`)`)
			if tt.declined {
				require.Error(t, err)
				require.Equal(t, http.MethodGet, last.method)
				return
			}
			require.NoError(t, err)
			require.Equal(t, http.MethodPost, last.method)
			require.Equal(t, "/api/kubernetes/v2/cluster/"+id+"/trigger/"+tt.trigger, last.path)
			require.Empty(t, last.body)
		})
	}
}
