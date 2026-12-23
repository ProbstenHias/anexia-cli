package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestStorageEndpointRead(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, req := server(t, 200, `{"identifier":"`+id+`","name":"primary","url":"https://example.invalid","endpoint_password":"hidden-password"}`)
	out, _, err := run(t, "--api-base-url", srv.URL, "--token", "test-token", "-o", "json", "storage", "endpoint", "get", id)
	require.NoError(t, err)
	require.Equal(t, "GET", req.method)
	require.Equal(t, "/api/object_storage/v2/endpoint/"+id, req.path)
	require.Contains(t, out, "primary")
	require.NotContains(t, out, "hidden-password")
}

func TestStorageInterfaceNotFound(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, req := server(t, http.StatusNotFound, `{"error":{"message":"interface missing"}}`)
	_, _, err := run(t, "--api-base-url", srv.URL, "--token", "test-token", "storage", "server-interface", "get", id)
	require.Equal(t, errmap.ExitNotFound, errmap.ExitCode(err))
	require.Equal(t, "GET", req.method)
	require.Equal(t, "/api/dynamic_volume/v2/storage_server_interfaces/"+id, req.path)
}

func TestStorageInterfaceOperations(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const path = "/api/dynamic_volume/v2/storage_server_interfaces"
	const listPath = "/api/dynamic_volume/v1/storage_server_interfaces.json"

	const item = `{"identifier":"` + id + `","name":"primary","ip_address":{"identifier":"` + id + `"},"critical_operation_password":"hidden-password"}`
	for _, tc := range []struct {
		verb, method, suffix, body string
		args                       []string
	}{
		{"list", "GET", "", "", []string{"--limit", "1"}},
		{"get", "GET", "/interface id", "", []string{"PRIMARY"}},
		{"create", "POST", "", `{"name":"primary","ip_address":"` + id + `"}`, []string{"--name", "primary", "--ip-address", id}},
		{"update", "PUT", "/" + id, `{"name":"new","ip_address":"` + id + `"}`, []string{id, "--name", "new"}},
		{"delete", "DELETE", "/" + id, "", []string{id, "--yes"}},
		{"update", "", "", "", []string{id}},
	} {
		t.Run(tc.verb+tc.method, func(t *testing.T) {
			isolate(t)
			calls := 0
			expectedPath := path + tc.suffix
			if tc.verb == "list" {
				expectedPath = listPath
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == tc.method && r.URL.Path == expectedPath {
					calls++
					body, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					if tc.body == "" {
						assert.Empty(t, body)
					} else {
						assert.JSONEq(t, tc.body, string(body))
					}
					if tc.verb == "get" {
						assert.Equal(t, path+"/interface%20id", r.URL.EscapedPath())
					}
				} else if tc.method == "" || r.Method != "GET" || (r.URL.Path != listPath && r.URL.Path != path+"/"+id) {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				if r.Method == "GET" && r.URL.Path == listPath {
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, `{"state":"success","messages":[],"data":{"page":1,"total_items":1,"total_pages":1,"limit":100,"data":[{"identifier":"interface id","name":"primary"}]}}`)
					} else {
						_, _ = io.WriteString(w, `{"state":"success","messages":[],"data":{"page":1,"total_items":1,"total_pages":1,"limit":100,"data":[]}}`)
					}
					return
				}
				_, _ = io.WriteString(w, item)
			}))
			defer srv.Close()
			out, notice, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "test-token", "-o", "json", "storage", "server-interface", tc.verb}, tc.args...)...)
			if tc.method == "" {
				require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
				require.Zero(t, calls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.Contains(t, out+notice, "primary")
			require.NotContains(t, out+notice, "hidden-password")
		})
	}
}
