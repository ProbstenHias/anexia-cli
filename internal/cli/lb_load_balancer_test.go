package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBLoadBalancerCRUD(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const base = "/api/LBaaS/v1/loadbalancer.json"
	object := map[string]string{"identifier": id, "name": "office", "ip_address": "192.0.2.1"}
	for _, tt := range []struct {
		verb, method, path string
		args               []string
	}{
		{"list", "GET", base, []string{"--limit", "1"}},
		{"get", "GET", base + "/" + id, []string{"OFFICE"}},
		{"create", "POST", base, []string{"--name", "office", "--address", "192.0.2.1"}},
		{"update", "PUT", base + "/" + id, []string{id, "--name", "new"}},
		{"delete", "DELETE", base + "/" + id, []string{id, "--yes"}},
	} {
		t.Run(tt.verb, func(t *testing.T) {
			isolate(t)
			seen := make(chan bool, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == tt.method && r.URL.Path == tt.path {
					select {
					case seen <- true:
					default:
						t.Error("duplicate operation")
					}
				}
				if r.Method == "POST" || r.Method == "PUT" {
					var body map[string]any
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, "192.0.2.1", body["ip_address"])
					if r.Method == "PUT" {
						assert.Equal(t, "new", body["name"])
					}
				}
				if r.Method == "DELETE" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				if r.Method == "GET" && r.URL.Path == base {
					items := []map[string]string{}
					if r.URL.Query().Get("page") == "1" {
						items = append(items, object)
					}
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": items}}))
					return
				}
				assert.NoError(t, json.NewEncoder(w).Encode(object))
			}))
			defer srv.Close()
			_, _, err := run(t, append([]string{"lb", "load-balancer", tt.verb, "--token", "test-token", "--api-base-url", srv.URL}, tt.args...)...)
			require.NoError(t, err)
			require.Len(t, seen, 1)
		})
	}
}
