package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBReadOnly(t *testing.T) {
	for _, tt := range []struct{ noun, endpoint string }{
		{"map", "map"}, {"certificate", "ssl"}, {"backend-switching-rule", "backendswitchingrule"},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			const id = "0123456789abcdef0123456789abcdef"
			base := "/api/LBaaS/v1/" + tt.endpoint + ".json"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}
				switch r.URL.Path {
				case base:
					if r.URL.Query().Get("page") == "1" {
						_, err := fmt.Fprintf(w, `{"data":{"data":[{"name":"example","identifier":%q}]}}`, id)
						assert.NoError(t, err)
					} else {
						_, err := fmt.Fprint(w, `{"data":{"data":[]}}`)
						assert.NoError(t, err)
					}
				case base + "/" + id:
					_, err := fmt.Fprintf(w, `{"identifier":%q}`, id)
					assert.NoError(t, err)
				default:
					t.Errorf("unexpected endpoint %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			args := []string{"lb", tt.noun, "--api-base-url", srv.URL, "--token", "test-token", "-o", "json"}
			out, _, err := run(t, append(args, "list", "--limit", "1")...)
			require.NoError(t, err)
			require.Contains(t, out, "example")
			out, _, err = run(t, append(args, "get", "EXAMPLE")...)
			require.NoError(t, err)
			require.Contains(t, out, id)
			if tt.noun != "backend-switching-rule" {
				out, _, err = run(t, "lb", tt.noun, "get", id, "-o", "tsv", "--token=test-token", "--api-base-url", srv.URL)
				require.NoError(t, err)
				require.Equal(t, "identifier\n"+id+"\n", out)
			}
		})
	}
}
