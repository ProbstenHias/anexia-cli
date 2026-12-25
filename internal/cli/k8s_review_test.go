package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestK8sUpdateReadsFreshResult(t *testing.T) {
	for _, tc := range []struct{ noun, flag, field, old, current string }{
		{"cluster", "api-server-allowlist", "apiserver_allowlist", "192.0.2.0/24", "null"},
		{"node-pool", "replicas", "name", "old-pool", ""},
	} {
		t.Run(tc.noun, func(t *testing.T) {
			isolate(t)
			const id = "0123456789abcdef0123456789abcdef"
			var changed atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPatch {
					changed.Store(true)
					w.WriteHeader(http.StatusNoContent)
					return
				}
				assert.Equal(t, http.MethodGet, r.Method)
				body := `{"identifier":"` + id + `","` + tc.field + `":"` + tc.old + `"}`
				if changed.Load() {
					body = `{"identifier":"` + id + `"`
					if tc.current != "" {
						body += `,"` + tc.field + `":` + tc.current
					}
					body += "}"
				}
				_, err := io.WriteString(w, body)
				assert.NoError(t, err)
			}))
			t.Cleanup(srv.Close)
			out, _, err := run(t, "k8s", tc.noun, "update", id, "--"+tc.flag+map[string]string{"cluster": "=", "node-pool": "=2"}[tc.noun], "-o", "json", "--token=test-token", "--api-base-url", srv.URL)
			require.NoError(t, err)
			require.True(t, changed.Load())
			require.NotContains(t, out, tc.old)
		})
	}
}

func TestK8sDeleteReportsAcceptedRequest(t *testing.T) {
	for _, noun := range []string{"cluster", "node-pool"} {
		t.Run(noun, func(t *testing.T) {
			isolate(t)
			const id = "0123456789abcdef0123456789abcdef"
			var deleted atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					deleted.Store(true)
					w.WriteHeader(http.StatusNoContent)
					return
				}
				assert.Equal(t, http.MethodGet, r.Method)
				if deleted.Load() {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, err := io.WriteString(w, `{"identifier":"`+id+`","name":"demo"}`)
				assert.NoError(t, err)
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, "k8s", noun, "delete", id, "--yes", "--wait", "--token=test-token", "--api-base-url", srv.URL)
			require.True(t, deleted.Load())
			require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
			require.ErrorContains(t, err, "deletion was started, but completion could not be confirmed")
		})
	}
}

func TestK8sNodePoolUpdateHelpExplainsReplacement(t *testing.T) {
	isolate(t)
	out, _, err := run(t, "k8s", "node-pool", "update", "--help")
	require.NoError(t, err)
	for _, flag := range []string{"labels", "annotations", "taints", "ssh-public-keys"} {
		require.Regexp(t, "--"+flag+"[^\n]*replace the existing set", out)
	}
}
