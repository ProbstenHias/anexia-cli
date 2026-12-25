package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBRuleParentFilters(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct{ noun, endpoint, parent string }{{"acl", "ACL", "backend"}, {"rule", "rule", "frontend"}} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/LBaaS/v1/"+tt.endpoint+".json", r.URL.Path)
				assert.Contains(t, r.URL.Query().Get("filters"), tt.parent+"="+id)
				w.Header().Set("Content-Type", "application/json")
				_, err := w.Write([]byte(`{"data":{"data":[]}}`))
				assert.NoError(t, err)
			}))
			defer srv.Close()
			out, _, err := run(t, "lb", tt.noun, "list", "--"+tt.parent, id, "--token", "test-token", "--api-base-url", srv.URL, "-o", "json")
			require.NoError(t, err)
			require.JSONEq(t, "[]", out)
		})
	}
}
