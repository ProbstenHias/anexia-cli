package cli_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestInventoryResourceListFiltersTypeBeforeLimit(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/core/v1/resource.json":
			switch r.URL.Query().Get("page") {
			case "1":
				_, _ = w.Write([]byte(`{"data":[{"name":"gone","identifier":"gone"},{"name":"disk","identifier":"r-1"}]}`))
			case "2":
				_, _ = w.Write([]byte(`{"data":[{"name":"vm","identifier":"r-2"},{"name":"more","identifier":"r-3"}]}`))
			default:
				t.Error("listed beyond the matching limit")
			}
		case "/api/core/v1/resource.json/gone":
			w.WriteHeader(http.StatusNotFound)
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
	out, _, err := run(t, "resource", "list", "--type", "vm", "--search", "x", "--limit", "1", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.JSONEq(t, `[{"name":"vm","identifier":"r-2"}]`, out)
}

func TestResourceTagIDsResolveAndReportPartialChanges(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const tag = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const path = "/api/core/v1/resource.json/" + id + "/tags"
	for _, verb := range []string{"add", "remove"} {
		t.Run(verb, func(t *testing.T) {
			isolate(t)
			var changed bool
			var attempts int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/core/v1/tags.json/" + tag:
					require.Equal(t, "add", verb)
					_, _ = w.Write([]byte(`{"name":"prod","identifier":"` + tag + `"}`))
				case "GET " + path:
					require.Equal(t, "remove", verb)
					_, _ = w.Write([]byte(`[{"name":"prod","identifier":"` + tag + `"}]`))
				case "POST " + path + "/prod", "DELETE " + path + "/prod":
					attempts++
					if verb == "add" && attempts < 3 {
						w.WriteHeader(http.StatusConflict)
						return
					}
					changed = true
					w.WriteHeader(http.StatusNoContent)
				case "POST " + path + "/fail", "DELETE " + path + "/fail":
					w.WriteHeader(http.StatusInternalServerError)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, "resource", "tag", verb, id, tag, "fail", "--token", "tok", "--api-base-url", srv.URL)
			require.True(t, changed)
			if verb == "add" {
				require.Equal(t, 3, attempts)
			}
			require.ErrorContains(t, err, `already changed ["prod"]`)
			require.ErrorContains(t, err, `tag "fail"`)
		})
	}
}

func TestResourceTagMutationErrors(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const path = "/api/core/v1/resource.json/" + id + "/tags"
	for _, tt := range []struct {
		name, verb, tags string
		status           int
	}{
		{"missing removal", "remove", "", http.StatusNotFound},
		{"invalid assignment", "add", `[]`, http.StatusUnprocessableEntity},
		{"existing assignment", "add", `[{"name":"prod #1"}]`, http.StatusUnprocessableEntity},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var reads int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					reads++
					require.Equal(t, path, r.URL.Path)
					_, _ = w.Write([]byte(tt.tags))
					return
				}
				require.Equal(t, path+"/prod #1", r.URL.Path)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"error":{"message":"original error"}}`))
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, "resource", "tag", tt.verb, id, "prod #1", "--token", "tok", "--api-base-url", srv.URL)
			if tt.name == "existing assignment" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "original error")
			}
			if tt.verb == "add" {
				require.Equal(t, 1, reads)
			} else {
				require.Zero(t, reads)
			}
		})
	}
}

func TestResourceGetResolvesSlashName(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/core/v1/resource.json" && r.URL.Query().Get("page") == "1":
			require.Equal(t, "10.0.0.0/24", r.URL.Query().Get("query"))
			_, _ = w.Write([]byte(`{"data":[{"identifier":"r-1","name":"10.0.0.0/24"}]}`))
		case r.URL.Path == "/api/core/v1/resource.json":
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			require.Equal(t, "/api/core/v1/resource.json/r-1", r.URL.Path)
			_, _ = w.Write([]byte(`{"identifier":"r-1","name":"10.0.0.0/24"}`))
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "resource", "get", "10.0.0.0/24", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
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

func TestResourceListTypeNeedsAnotherFilter(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{}`)
	_, _, err := run(t, "resource", "list", "--type", "vm", "--token", "tok", "--api-base-url", srv.URL)
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "--search or --tag")
	require.Empty(t, last.method)
}

func TestResourceHelpNamesItsTimeout(t *testing.T) {
	isolate(t)
	stdout, _, err := run(t, "resource", "--help")
	require.NoError(t, err)
	require.Contains(t, stdout, "Work with Anexia resources")
	require.Contains(t, stdout, "2m0s")
}
