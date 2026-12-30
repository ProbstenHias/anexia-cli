package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLBLiveIndexAndState(t *testing.T) {
	isolate(t)
	for _, noun := range []string{"acl", "rule", "load-balancer", "backend"} {
		t.Run(noun, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, err := fmt.Fprintf(w, `{"identifier":%q,"name":"office","index":"","state":{"id":"2","title":"Deployment Error","type":0},"frontend":{"identifier":"front"}}`, lbTestID)
				if err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(srv.Close)
			for _, verb := range []string{"get", "update", "delete"} {
				args := []string{"lb", noun, verb, lbTestID, "--token=test-token", "--api-base-url", srv.URL, "-o", "json"}
				if verb == "update" {
					args = append(args, "--name=renamed")
				}
				if verb == "delete" {
					args = append(args, "--yes")
				}
				out, _, err := run(t, args...)
				require.NoError(t, err, verb)
				if verb != "delete" {
					require.Contains(t, out, "Deployment Error")
				}
			}
		})
	}
}

func TestLBCreateRequiresIndex(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("missing index reached API")
		http.Error(w, "index is required", http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)
	for noun, flags := range map[string][]string{"acl": {"--criterion=src", "--value=192.0.2.0/24"}, "rule": {"--type=connection", "--action=deny"}} {
		_, _, err := run(t, append([]string{"lb", noun, "create", "--name=demo", "--frontend=" + lbTestID, "--token=test-token", "--api-base-url", srv.URL}, flags...)...)
		require.ErrorContains(t, err, `required flag(s) "index"`)
	}
}

func TestLBLoadBalancerListIdentityColumns(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeCompletionLocations(w, `{"name":"office","identifier":"`+lbTestID+`"}`)
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "lb", "load-balancer", "list", "--limit=1", "-o", "tsv", "--token=test-token", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "name\tidentifier\noffice\t"+lbTestID+"\n", out)
}

func TestLBDeleteWaitNamesRule(t *testing.T) {
	isolate(t)
	var deleted atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			deleted.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case deleted.Load():
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, err := fmt.Fprintf(w, `{"identifier":%q,"name":"deny traffic","index":""}`, lbTestID)
			if err != nil {
				t.Error(err)
			}
		}
	}))
	t.Cleanup(srv.Close)
	_, notices, err := run(t, "lb", "rule", "delete", lbTestID, "--yes", "--wait", "--token=test-token", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.True(t, deleted.Load())
	require.Contains(t, notices, `waiting for rule "deny traffic" (`+lbTestID+")")
}
