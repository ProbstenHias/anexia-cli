package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBClusterResources(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct{ noun, endpoint string }{{"cluster", "clusters"}, {"node", "nodes"}, {"cluster-load-balancer", "load_balancers"}} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/LBaaSv2/v1/"+tt.endpoint+".json/"+id, r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				_, err := w.Write([]byte(`{"identifier":"` + id + `","name":"office"}`))
				assert.NoError(t, err)
			}))
			defer srv.Close()
			out, _, err := run(t, "lb", tt.noun, "get", id, "--api-base-url", srv.URL, "--token", "test-token")
			require.NoError(t, err)
			require.Contains(t, out, "office")
		})
	}
}

func TestLBClusterWaitFailure(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"identifier":"` + id + `","name":"office","state":{"id":"failed","title":"Failed","type":0}}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()
	_, _, err := run(t, "lb", "cluster", "create", "--name=office", "--implementation=haproxy", "--wait", "--api-base-url", srv.URL, "--token", "test-token")
	require.ErrorContains(t, err, "entered error state")
	require.ErrorContains(t, err, "created cluster")
	require.ErrorContains(t, err, id)
}
