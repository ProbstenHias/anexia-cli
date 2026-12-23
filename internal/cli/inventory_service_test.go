package cli_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInventoryServiceResultLimit(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{"data":[{"identifier":"s-1","name":"first"},{"identifier":"s-2","name":"second"}]}`)
	stdout, _, err := run(t, "service", "list", "--limit", "1", "--output", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, http.MethodGet, last.method)
	require.Equal(t, "/api/core/v1/service.json", last.path)
	require.Contains(t, last.query, "page=1")
	require.JSONEq(t, `[{"identifier":"s-1","name":"first","title":"","category":""}]`, stdout)
}
