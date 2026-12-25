package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestK8sNodePoolChildCreate(t *testing.T) {
	const pool = "11111111111111111111111111111111"
	const vlan = "22222222222222222222222222222222"
	for _, tt := range []struct {
		noun  string
		flags []string
		want  string
	}{
		{noun: "disk", flags: []string{"--size", "5"}, want: `{"nodepool":"` + pool + `","name":"data","size_bytes":5368709120}`},
		{noun: "network", flags: []string{"--vlan", vlan, "--bandwidth-limit", "1gbit"}, want: `{"nodepool":"` + pool + `","name":"data","vlan":"` + vlan + `","bandwidth_limit":"1000"}`},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{"name":"data"}`)
			args := append([]string{"k8s", "node-pool", tt.noun, "create", "--node-pool", pool, "--name", "data", "--token", "tok", "--api-base-url", srv.URL}, tt.flags...)
			_, _, err := run(t, args...)
			require.NoError(t, err)
			require.Equal(t, http.MethodPost, last.method)
			require.Equal(t, "/api/kubernetes/v2/node_pool_"+tt.noun, last.path)
			require.JSONEq(t, tt.want, last.body)
		})
	}
}

func TestK8sNodePoolChildScopedOperations(t *testing.T) {
	const pool = "11111111111111111111111111111111"
	const id = "22222222222222222222222222222222"
	const collection = "/api/kubernetes/v2/node_pool_"
	tests := []struct {
		noun, verb, input, actualPool string
		flags                         []string
		status, exit                  int
		methods                       []string
	}{
		{noun: "disk", verb: "list", flags: []string{"--limit", "1"}, methods: []string{http.MethodGet}},
		{noun: "network", verb: "list", flags: []string{"--limit", "1"}, methods: []string{http.MethodGet}},
		{noun: "disk", verb: "get", input: "data", actualPool: pool, methods: []string{http.MethodGet, http.MethodGet, http.MethodGet}},
		{noun: "network", verb: "get", input: id, actualPool: pool, methods: []string{http.MethodGet}},
		{noun: "disk", verb: "update", input: id, actualPool: pool, flags: []string{"--size", "6"}, methods: []string{http.MethodGet, http.MethodPatch}},
		{noun: "network", verb: "update", input: id, actualPool: pool, flags: []string{"--name", "renamed"}, methods: []string{http.MethodGet, http.MethodPatch}},
		{noun: "disk", verb: "delete", input: id, actualPool: pool, flags: []string{"--yes"}, status: http.StatusNoContent, methods: []string{http.MethodGet, http.MethodDelete}},
		{noun: "network", verb: "delete", input: id, actualPool: pool, flags: []string{"--yes"}, status: http.StatusForbidden, exit: 3, methods: []string{http.MethodGet, http.MethodDelete}},
		{noun: "disk", verb: "delete", input: id, actualPool: id, flags: []string{"--yes"}, exit: 4, methods: []string{http.MethodGet}},
	}
	for _, tt := range tests {
		t.Run(tt.noun+"/"+tt.verb+"/"+strconv.Itoa(tt.status)+"/"+strconv.Itoa(tt.exit), func(t *testing.T) {
			isolate(t)
			var methods []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case collection + tt.noun:
					assert.Equal(t, pool, r.URL.Query().Get("nodepool"))
					assert.NotEmpty(t, r.URL.Query().Get("limit"))
					data := []map[string]string{{"identifier": id, "name": "data"}}
					if r.URL.Query().Get("page") == "2" {
						data = nil
					}
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": data}))
				case collection + tt.noun + "/" + id:
					if tt.status != 0 && r.Method == http.MethodDelete {
						w.WriteHeader(tt.status)
						return
					}
					if r.Method == http.MethodPatch {
						var payload map[string]any
						assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
						if tt.noun == "disk" {
							assert.Equal(t, map[string]any{"size_bytes": float64(6 << 30)}, payload)
						} else {
							assert.Equal(t, map[string]any{"name": "renamed"}, payload)
						}
					}
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"identifier": id, "name": "data", "nodepool": map[string]string{"identifier": tt.actualPool}}))
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)
			args := []string{"k8s", "node-pool", tt.noun, tt.verb, "--node-pool", pool, "--token", "tok", "--api-base-url", srv.URL}
			if tt.input != "" {
				args = append(args, tt.input)
			}
			stdout, _, err := run(t, append(args, tt.flags...)...)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "error: %v", err)
			require.Equal(t, tt.methods, methods)
			if tt.verb == "list" || tt.verb == "get" {
				require.Contains(t, stdout, "data")
			}
		})
	}
}

func TestK8sNodePoolNetworkResolvesScopeAndVLANNames(t *testing.T) {
	isolate(t)
	const pool = "11111111111111111111111111111111"
	const vlan = "22222222222222222222222222222222"
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/vlan/v1/vlan.json", "/api/kubernetes/v1/node_pool.json":
			assert.NotEmpty(t, r.URL.Query().Get("page"))
			id, name := pool, "workers"
			if r.URL.Path == "/api/vlan/v1/vlan.json" {
				id, name = vlan, "private"
			}
			data := []map[string]string{{"identifier": id, "name": name}}
			if r.URL.Query().Get("page") == "2" {
				data = []map[string]string{}
			}
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": data}}))
		case "/api/kubernetes/v2/node_pool_network":
			assert.Equal(t, http.MethodPost, r.Method)
			var payload map[string]string
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
			assert.Equal(t, map[string]string{"name": "data", "nodepool": pool, "vlan": vlan}, payload)
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"name": "data"}))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "k8s", "node-pool", "network", "create", "--node-pool", "Workers", "--name", "data", "--vlan", "PRIVATE", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, []string{"/api/vlan/v1/vlan.json", "/api/vlan/v1/vlan.json", "/api/kubernetes/v1/node_pool.json", "/api/kubernetes/v1/node_pool.json", "/api/kubernetes/v2/node_pool_network"}, paths)
}
