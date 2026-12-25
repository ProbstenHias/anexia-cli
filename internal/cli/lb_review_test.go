package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBDefinitionFile(t *testing.T) {
	for _, tt := range []struct{ name, input string }{
		{"unknown", `{"frontends":[],"backends":[],"typo":[]}`},
		{"trailing", `{"frontends":[],"backends":[]} {}`},
		{"missing", `{}`},
		{"null", `null`},
		{"null field", `{"frontends":null,"backends":[]}`},
		{"empty arrays", `{"frontends":[],"backends":[]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPut {
					assert.Equal(t, "empty arrays", tt.name, "invalid definitions must not be sent")
				}
				assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"identifier": "0123456789abcdef0123456789abcdef", "name": "office"}))
			}))
			defer srv.Close()
			_, _, err := runWithInput(t, tt.input, "lb", "cluster-load-balancer", "update", "0123456789abcdef0123456789abcdef", "--definition-file=-", "--token=test-token", "--api-base-url", srv.URL)
			if tt.name == "empty arrays" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, "invalid usage")
		})
	}
}

func TestLBEmptyParentAndMissingName(t *testing.T) {
	isolate(t)
	for _, verb := range []string{"get", "update", "delete"} {
		_, _, err := run(t, "lb", "backend", verb, "0123456789abcdef0123456789abcdef", "--load-balancer=")
		require.ErrorContains(t, err, "--load-balancer must not be empty")
	}
	for _, noun := range []string{"acl", "rule"} {
		_, _, err := run(t, "lb", noun, "create")
		require.ErrorContains(t, err, `required flag(s)`)
		require.ErrorContains(t, err, `"name"`)
	}
}

func TestLBDeleteWaitPastError(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if gets.Add(1) == 3 {
			http.NotFound(w, r)
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"identifier": id, "name": "office", "state": map[string]any{"id": "failed", "type": 0}}))
	}))
	defer srv.Close()
	_, notices, err := run(t, "lb", "cluster", "delete", id, "--wait", "--wait-timeout=3s", "--yes", "--token=test-token", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, notices, "deleted cluster")
}
