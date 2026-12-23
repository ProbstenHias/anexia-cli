package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStorageUserWrites(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		verb, method, suffix, body string
		args                       []string
	}{
		{"create", "POST", "", `{"user_name":"alice","full_name":"Alice","enabled":false,"tenant":"` + id + `","backend":"` + id + `","customer_identifier":"","share":false}`, []string{"--name", "alice", "--full-name", "Alice", "--tenant", id, "--backend", id, "--enabled=false"}},
		{"update", "PATCH", "/" + id, `{"enabled":false}`, []string{id, "--enabled=false"}},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{"identifier":"`+id+`","user_name":"alice"}`)
			out, _, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "test-token", "storage", "user", tc.verb}, tc.args...)...)
			require.NoError(t, err)
			require.Equal(t, tc.method, req.method)
			require.Equal(t, "/api/object_storage/v2/user"+tc.suffix, req.path)
			require.JSONEq(t, tc.body, req.body)
			require.Contains(t, out, "alice")
		})
	}
}

func TestStorageUserAndKeyReads(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ noun, verb, format string }{
		{"user", "list", "json"}, {"user", "get", "json"}, {"user", "delete", "json"}, {"key", "list", "yaml"}, {"key", "get", "tsv"},
	} {
		t.Run(tc.noun+" "+tc.verb, func(t *testing.T) {
			isolate(t)
			const item = `{"identifier":"` + id + `","name":"alice","user_name":"alice","secret_url":"private-link"}`
			base := "/api/object_storage/v2/" + tc.noun
			calls := []string{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				assert.Empty(t, body)
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case base:
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, "["+item+"]")
					} else {
						_, _ = io.WriteString(w, `[]`)
					}
				case base + "/" + id:
					_, _ = io.WriteString(w, item)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			args := []string{"--api-base-url", srv.URL, "--token", "test-token", "-o", tc.format, "storage", tc.noun, tc.verb}
			switch tc.verb {
			case "list":
				args = append(args, "--limit", "1")
			case "get":
				args = append(args, "ALICE")
			case "delete":
				args = append(args, id, "--yes")
			}
			out, notice, err := run(t, args...)
			require.NoError(t, err)
			switch tc.verb {
			case "list":
				require.Equal(t, []string{"GET " + base}, calls)
				require.Contains(t, out, "alice")
			case "get":
				require.Equal(t, []string{"GET " + base, "GET " + base, "GET " + base + "/" + id}, calls)
				require.Contains(t, out, "alice")
			case "delete":
				require.Equal(t, []string{"GET " + base + "/" + id, "DELETE " + base + "/" + id}, calls)
			}
			require.NotContains(t, out+notice, "private-link")
		})
	}
}
