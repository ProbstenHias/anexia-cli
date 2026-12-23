package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"
)

func TestStorageReadByID(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ noun, path string }{{"region", "region"}, {"backend", "s3_backend"}} {
		t.Run(tc.noun, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{"identifier":"`+id+`","name":"test storage","backend_password":"never show this"}`)
			out, _, err := run(t, "storage", tc.noun, "get", id, "-o", "json", "--api-base-url", srv.URL, "--token", "test-token")
			require.NoError(t, err)
			require.Equal(t, "GET", req.method)
			require.Equal(t, "/api/object_storage/v2/"+tc.path+"/"+id, req.path)
			require.Contains(t, out, "test storage")
			require.NotContains(t, out, "never show this")
		})
	}
}

func TestStorageRegionListAndName(t *testing.T) {
	for _, verb := range []string{"list", "get"} {
		t.Run(verb, func(t *testing.T) {
			isolate(t)
			const path = "/api/object_storage/v2/region"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				assert.Equal(t, "GET", r.Method)
				switch r.URL.Path {
				case path:
					assert.Contains(t, r.URL.Query().Get("attributes"), "name")
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, `[{"identifier":"r1","name":"Vienna"}]`)
						return
					}
					_, _ = io.WriteString(w, `[]`)
				case path + "/r1":
					assert.Equal(t, "get", verb)
					_, _ = io.WriteString(w, `{"identifier":"r1","name":"Vienna","description":"Central"}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			args := []string{"storage", "region", verb, "--api-base-url", srv.URL, "--token", "test-token", "-o", "json"}
			if verb == "get" {
				args = append(args, "vienna")
			}
			out, _, err := run(t, args...)
			require.NoError(t, err)
			require.Contains(t, out, "Vienna")
			if verb == "get" {
				require.Contains(t, out, "Central")
			}
		})
	}
}
