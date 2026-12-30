package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestK8sCreateWaitReportsExistingResource(t *testing.T) {
	const id = "11111111111111111111111111111111"
	for _, spec := range []struct {
		noun, path string
		flags      []string
	}{
		{"cluster", "cluster", []string{"--location", id, "--api-server-allowlist", "192.0.2.0/24"}},
		{"node-pool", "node_pool", []string{"--cluster", id, "--cpus", "2", "--memory", "4", "--disk", "20"}},
	} {
		for _, state := range []struct {
			name, json, timeout string
			exit                int
		}{
			{"error", `{"id":"1","type":0,"title":"provisioning failed"}`, "2s", 1},
			{"timeout", `{"id":"2","type":2}`, "100ms", 5},
		} {
			t.Run(spec.noun+"/"+state.name, func(t *testing.T) {
				isolate(t)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					path := "/api/kubernetes/v1/" + spec.path + ".json"
					switch r.Method {
					case http.MethodPost:
						assert.Equal(t, path, r.URL.Path)
						_, err := fmt.Fprintf(w, `{"identifier":%q}`, id)
						assert.NoError(t, err)
					case http.MethodGet:
						assert.Equal(t, path+"/"+id, r.URL.Path)
						_, err := fmt.Fprintf(w, `{"state":%s}`, state.json)
						assert.NoError(t, err)
					default:
						t.Errorf("unexpected method %s", r.Method)
					}
				}))
				t.Cleanup(srv.Close)
				args := []string{"k8s", spec.noun, "create", "--name", "demo", "--wait", "--wait-timeout", state.timeout, "--token", "tok", "--api-base-url", srv.URL}
				_, _, err := run(t, append(args, spec.flags...)...)
				require.Equal(t, state.exit, errmap.ExitCode(err), "%v", err)
				require.ErrorContains(t, err, "created")
				require.ErrorContains(t, err, id)
			})
		}
	}
}

func TestK8sDeleteRejectsInvalidWaitTimeoutBeforeRequest(t *testing.T) {
	for _, noun := range []string{"cluster", "node-pool"} {
		t.Run(noun, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{"identifier":"11111111111111111111111111111111","name":"demo"}`)
			_, stderr, err := runWithInput(t, "y\n", "k8s", noun, "delete", "11111111111111111111111111111111", "--wait", "--wait-timeout=0s", "--token", "tok", "--api-base-url", srv.URL)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, "--wait-timeout must be greater than zero")
			require.Empty(t, last.method)
			require.Empty(t, stderr)
		})
	}
}
