package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBParentFilter(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct{ noun, flag, query string }{
		{"backend", "load-balancer", "load_balancer"}, {"server", "backend", "backend"},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/LBaaS/v1/"+tt.noun+".json", r.URL.Path)
				assert.Equal(t, tt.query+"="+id, r.URL.Query().Get("filters"))
				w.Header().Set("Content-Type", "application/json")
				_, err := fmt.Fprint(w, `{"data":{"data":[]}}`)
				assert.NoError(t, err)
			}))
			defer srv.Close()
			out, _, err := run(t, "lb", tt.noun, "list", "--"+tt.flag, id, "--api-base-url", srv.URL, "--token", "test-token", "-o", "json")
			require.NoError(t, err)
			require.JSONEq(t, `[]`, out)
		})
	}
}
