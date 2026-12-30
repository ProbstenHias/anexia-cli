package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestK8sClusterCreateResolvesPrefixCIDR(t *testing.T) {
	isolate(t)
	const prefixID = "22222222222222222222222222222222"
	var prefix any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ipam/v1/prefix.json":
			assert.Equal(t, http.MethodGet, r.Method)
			data := `[{"identifier":"` + prefixID + `","name":"10.42.0.0/24"}]`
			if r.URL.Query().Get("page") == "2" {
				data = `[]`
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": json.RawMessage(data)}}); err != nil {
				t.Error(err)
			}
		case "/api/kubernetes/v1/cluster.json":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			prefix = body["internal_ipv4_prefix"]
			if err := json.NewEncoder(w).Encode(map[string]string{"name": "demo"}); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "k8s", "cluster", "create", "--api-server-allowlist", "192.0.2.0/24", "--name", "demo", "--location", "11111111111111111111111111111111", "--internal-ipv4-prefix", "10.42.0.0/24", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, prefixID, prefix)
}
