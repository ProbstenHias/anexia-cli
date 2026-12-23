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

func TestStorageTenant(t *testing.T) {
	const base = "/api/object_storage/v2/tenant"
	const id = "0123456789abcdef0123456789abcdef"
	const item = `{"name":"Team","identifier":"` + id + `","password":"returned-secret"}`
	for _, tc := range []struct {
		name, method, path, body string
		args                     []string
	}{
		{"list", "GET", base, "", []string{"list", "--limit", "1"}},
		{"get by name", "GET", base + "/" + id, "", []string{"get", "team"}},
		{"get yaml", "GET", base + "/" + id, "", []string{"get", id, "-o", "yaml"}},
		{"update empty description and zero quota", "PATCH", base + "/" + id, `{"description":"","quota":0}`, []string{"update", id, "--description=", "--quota=0"}},
		{"update quota only", "PATCH", base + "/" + id, `{"quota":1073741824}`, []string{"update", id, "--quota=1"}},
		{"delete", "DELETE", base + "/" + id, "", []string{"delete", id, "--yes"}},
		{"no create", "", "", "", []string{"create"}},
		{"no password flag", "", "", "", []string{"update", id, "--password-file=-"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == tc.method && r.URL.Path == tc.path {
					calls++
					body, err := io.ReadAll(r.Body)
					if !assert.NoError(t, err) {
						return
					}
					if tc.body == "" {
						assert.Empty(t, body)
					} else {
						assert.JSONEq(t, tc.body, string(body))
					}
				} else if tc.method == "" || r.Method != "GET" || (r.URL.Path != base && r.URL.Path != base+"/"+id) {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				if r.Method == "GET" && r.URL.Path == base {
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, "["+item+"]")
					} else {
						_, _ = io.WriteString(w, `[]`)
					}
					return
				}
				_, _ = io.WriteString(w, item)
			}))
			defer srv.Close()
			args := append([]string{"--api-base-url", srv.URL, "--token", "test-token", "-o", "json", "storage", "tenant"}, tc.args...)
			out, notice, err := run(t, args...)
			if tc.method == "" {
				require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
				require.Zero(t, calls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			if tc.method != "DELETE" {
				require.Contains(t, out, "Team")
			}
			require.NotContains(t, out, "password")
			require.NotContains(t, out+notice, "secret")
		})
	}
}
