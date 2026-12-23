package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInventoryTagListLimit(t *testing.T) {
	isolate(t)
	srv, _ := server(t, http.StatusOK, `{"data":[{"name":"one"},{"name":"two"}]}`)
	stdout, _, err := run(t, "tag", "list", "--limit", "1", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.JSONEq(t, `[{"name":"one","identifier":""}]`, stdout)
}

func TestInventoryTagCreateResolvesServiceName(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/core/v1/service.json":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"data":[{"name":"Compute","identifier":"s-1"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/api/core/v1/tags.json":
			require.Equal(t, http.MethodPost, r.Method)
			var body map[string]string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "s-1", body["service_identifier"])
			_, _ = w.Write([]byte(`{"name":"prod","identifier":"t-1"}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	stdout, _, err := run(t, "tag", "create", "--name", "prod", "--service", "compute", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stdout, "t-1")
}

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
