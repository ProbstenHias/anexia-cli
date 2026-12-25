package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBScopedCompletion(t *testing.T) {
	isolate(t)
	const first = "11111111111111111111111111111111"
	const second = "22222222222222222222222222222222"
	const third = "33333333333333333333333333333333"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		switch r.URL.Path {
		case "/api/LBaaS/v1/backend.json":
			assert.Equal(t, "load_balancer="+lbTestID, r.URL.Query().Get("filters"))
			if r.URL.Query().Get("page") == "1" {
				writeCompletionLocations(w, fmt.Sprintf(`{"identifier":%q,"name":"shared"},{"identifier":%q,"name":"Shared"},{"identifier":%q,"name":"unique"}`, first, second, third))
			} else {
				writeCompletionLocations(w, "")
			}
		case "/api/LBaaS/v1/backend.json/" + first, "/api/LBaaS/v1/backend.json/" + third:
			w.Header().Set("Content-Type", "application/json")
			_, err := fmt.Fprint(w, `{"name":"backend"}`)
			assert.NoError(t, err)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	args := []string{"lb", "backend", "get", "--load-balancer", lbTestID, "--token=test-token", "--api-base-url", srv.URL}
	assertCompletion(t, first+"\tshared\n"+second+"\tShared\nunique\t"+third+"\n:4\n", append([]string{"__complete"}, append(args, "")...)...)
	for _, selected := range []string{first, "unique"} {
		_, _, err := run(t, append(args, selected)...)
		require.NoError(t, err)
	}
}

func TestLBCompletionUnavailableV2(t *testing.T) {
	isolate(t)
	for _, tc := range []struct{ path, endpoint string }{{"cluster", "clusters"}, {"node", "nodes"}, {"cluster-load-balancer", "load_balancers"}} {
		t.Run(tc.path, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/LBaaSv2/v1/"+tc.endpoint+".json", r.URL.Path)
				http.Error(w, "account has no LBaaSv2 access", http.StatusNotFound)
			}))
			t.Cleanup(srv.Close)
			assertCompletion(t, ":4\n", "__complete", "lb", tc.path, "get", "--debug", "--token=test-token", "--api-base-url", srv.URL, "")
			require.EqualValues(t, 1, calls.Load())
		})
	}
}

func TestLBDefaultBackendCompletionScope(t *testing.T) {
	isolate(t)
	const backend = "fedcba9876543210fedcba9876543210"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		switch r.URL.Path {
		case "/api/LBaaS/v1/backend.json":
			assert.Equal(t, "load_balancer="+lbTestID, r.URL.Query().Get("filters"))
			if r.URL.Query().Get("page") == "1" {
				writeCompletionLocations(w, fmt.Sprintf(`{"identifier":%q,"name":"shared"}`, backend))
			} else {
				writeCompletionLocations(w, "")
			}
		case "/api/LBaaS/v1/frontend.json/" + lbTestID:
			w.Header().Set("Content-Type", "application/json")
			_, err := fmt.Fprintf(w, `{"load_balancer":{"identifier":%q}}`, lbTestID)
			assert.NoError(t, err)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	base := []string{"__complete", "--token=test-token", "--api-base-url", srv.URL, "lb", "frontend"}
	assertCompletion(t, ":4\n", append(base, "create", "--default-backend", "")...)
	assertCompletion(t, "shared\t"+backend+"\n:4\n", append(base, "create", "--load-balancer", lbTestID, "--default-backend", "sh")...)
	assertCompletion(t, "shared\t"+backend+"\n:4\n", append(base, "update", lbTestID, "--default-backend", "sh")...)
}

func TestLBReadOnlyGetCompletion(t *testing.T) {
	isolate(t)
	for _, tc := range []struct{ noun, endpoint string }{{"map", "map"}, {"certificate", "ssl"}, {"backend-switching-rule", "backendswitchingrule"}} {
		t.Run(tc.noun, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/LBaaS/v1/"+tc.endpoint+".json", r.URL.Path)
				if r.URL.Query().Get("page") == "1" {
					writeCompletionLocations(w, fmt.Sprintf(`{"identifier":%q,"name":"shared"}`, lbTestID))
				} else {
					writeCompletionLocations(w, "")
				}
			}))
			t.Cleanup(srv.Close)
			assertCompletion(t, "shared\t"+lbTestID+"\n:4\n", "__complete", "lb", tc.noun, "get", "--token=test-token", "--api-base-url", srv.URL, "sh")
		})
	}
}
