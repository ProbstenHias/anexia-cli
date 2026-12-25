package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestK8sChildCompletionScope(t *testing.T) {
	isolate(t)
	const pool = "11111111111111111111111111111111"
	for _, tc := range []struct {
		noun        string
		unavailable bool
	}{{"disk", false}, {"network", false}, {"network", true}} {
		t.Run(tc.noun, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/kubernetes/v2/node_pool_"+tc.noun, r.URL.Path)
				assert.Equal(t, pool, r.URL.Query().Get("nodepool"))
				if r.URL.Query().Get("page") == "1" {
					writeCompletionLocations(w, `{"identifier":"22222222222222222222222222222222","name":"shared"},{"identifier":"33333333333333333333333333333333","name":"Shared"}`)
					return
				}
				if tc.unavailable {
					http.NotFound(w, r)
					return
				}
				writeCompletionLocations(w, "")
			}))
			t.Cleanup(srv.Close)
			want := "22222222222222222222222222222222\tshared\n33333333333333333333333333333333\tShared\n:4\n"
			if tc.unavailable {
				want = ":4\n"
			}
			assertCompletion(t, want, "__complete", "k8s", "node-pool", tc.noun, "get", "--node-pool", pool, "--token=test-token", "--api-base-url", srv.URL, "")
		})
	}
}
