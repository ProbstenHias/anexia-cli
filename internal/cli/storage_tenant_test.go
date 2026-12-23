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
		{"create", "POST", base, `{"name":"Team","description":"team storage","user":"operator","backend":"` + id + `","password":"input-secret","quota":0}`, []string{"create", "--name", "Team", "--description", "team storage", "--user", "operator", "--backend", id, "--password-file", "-", "--quota", "0"}},
		{"update", "PATCH", base + "/" + id, `{"name":"New","description":"new description","user":"new user","password":"input-secret","quota":0}`, []string{"update", id, "--name", "New", "--description", "new description", "--user", "new user", "--password-file", "-", "--quota", "0"}},
		{"rejected password", "PATCH", base + "/" + id, `{"password":"input-secret"}`, []string{"update", id, "--password-file", "-"}},
		{"delete", "DELETE", base + "/" + id, "", []string{"delete", id, "--yes"}},
		{"empty name", "", "", "", []string{"update", id, "--name="}},
		{"empty description", "", "", "", []string{"update", id, "--description="}},
		{"empty user", "", "", "", []string{"update", id, "--user="}},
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
					if tc.name == "rejected password" {
						w.WriteHeader(http.StatusUnprocessableEntity)
						_, _ = io.WriteString(w, `{"error":{"message":"invalid input-secret","validation":{"password":"input-secret"}}}`)
						return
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
			out, notice, err := runWithInput(t, "input-secret\n", args...)
			if tc.name == "rejected password" {
				require.Error(t, err)
				require.Equal(t, 1, calls)
				require.NotContains(t, err.Error()+out+notice, "input-secret")
				return
			}
			if tc.method == "" {
				require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
				require.ErrorContains(t, err, "must not be empty")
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
