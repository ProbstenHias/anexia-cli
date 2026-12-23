package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInventoryTagDeleteInfersService(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	var deleted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			require.Equal(t, "/api/core/v1/tags.json/"+id, r.URL.Path)
			require.Equal(t, "s-1", r.URL.Query().Get("service_identifier"))
			deleted = true
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"name":"prod","identifier":"` + id + `","organisation_assignments":[{"service":{"name":"vm","identifier":"s-1"}}]}`))
	}))
	t.Cleanup(srv.Close)
	_, stderr, err := runWithInput(t, "y\n", "tag", "delete", id, "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.True(t, deleted)
	require.Contains(t, stderr, "prod")
}
