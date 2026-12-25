package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestK8sNodePoolSparseUpdate(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	var patch request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			patch = request{method: r.Method, path: r.URL.Path, body: string(body)}
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"identifier":"`+id+`","name":"workers"}`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "k8s", "node-pool", "update", id, "--replicas=0", "--memory=4", "--autoscaler-enabled=false", "--labels=", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, http.MethodPatch, patch.method)
	require.Equal(t, "/api/kubernetes/v2/node_pool/"+id, patch.path)
	require.JSONEq(t, `{"replicas":0,"memory":4294967296,"autoscaler_enabled":false,"labels":""}`, patch.body)
}
