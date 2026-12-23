package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInventoryResourceListFiltersTypeBeforeLimit(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/core/v1/resource.json":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"data":[{"name":"disk","identifier":"r-1"},{"name":"vm","identifier":"r-2"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/api/core/v1/resource.json/r-1":
			_, _ = w.Write([]byte(`{"resource_type":{"name":"Disk"}}`))
		case "/api/core/v1/resource.json/r-2":
			_, _ = w.Write([]byte(`{"resource_type":{"name":"VM"}}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "resource", "list", "--type", "vm", "--limit", "1", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.JSONEq(t, `[{"name":"vm","identifier":"r-2"}]`, out)
}

func TestInventoryResourceTagListUsesTagEndpoint(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, last := server(t, http.StatusOK, `[{"name":"prod","identifier":"t-1"}]`)
	out, _, err := run(t, "resource", "tag", "list", id, "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "/api/core/v1/resource.json/"+id+"/tags", last.path)
	require.JSONEq(t, `[{"name":"prod","identifier":"t-1"}]`, out)
}
