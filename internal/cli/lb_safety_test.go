package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

const (
	lbTestID   = "0123456789abcdef0123456789abcdef"
	lbTestPath = "/api/LBaaS/v1/loadbalancer.json"
)

func TestLBUpdateWaitOutcome(t *testing.T) {
	for _, tt := range []struct {
		name, state, want string
		status            int
	}{
		{"poll rejected", "", "Forbidden", http.StatusForbidden},
		{"pending timeout", "4", "--wait-timeout", http.StatusOK},
		{"deployment failed", "2", "entered error state", http.StatusOK},
		{"deployed", "3", "", http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var updated atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, lbTestPath+"/"+lbTestID, r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPut {
					var body map[string]any
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, "new", body["name"])
					assert.Equal(t, "192.0.2.1", body["ip_address"])
					updated.Store(true)
				} else {
					assert.Equal(t, http.MethodGet, r.Method)
					if updated.Load() && tt.status != http.StatusOK {
						w.WriteHeader(tt.status)
						return
					}
				}
				assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"identifier": lbTestID, "name": "office", "ip_address": "192.0.2.1", "state": map[string]any{"state": map[string]string{"id": tt.state}}}))
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, "lb", "load-balancer", "update", lbTestID, "--name=new", "--wait", "--wait-timeout=100ms", "--token=test-token", "--api-base-url", srv.URL)
			require.True(t, updated.Load())
			switch tt.state {
			case "3":
				require.NoError(t, err)
				return
			case "4":
				require.ErrorIs(t, err, command.ErrWaitTimeout)
			case "":
				require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
			}
			require.ErrorContains(t, err, "updated load-balancer")
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestLBDeleteRefusesUnsafeTargets(t *testing.T) {
	for _, tt := range []struct {
		name, target, input, want string
		code                      int
	}{
		{"declined", lbTestID, "n\n", "office", errmap.ExitCanceled},
		{"ambiguous", "office", "y\n", "use an identifier", errmap.ExitUsage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			const other = "fedcba9876543210fedcba9876543210"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !assert.Equal(t, http.MethodGet, r.Method) {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				item := map[string]string{"identifier": lbTestID, "name": "office"}
				if tt.target == lbTestID {
					assert.Equal(t, lbTestPath+"/"+lbTestID, r.URL.Path)
					assert.NoError(t, json.NewEncoder(w).Encode(item))
					return
				}
				assert.Equal(t, lbTestPath, r.URL.Path)
				items := []map[string]string{}
				if r.URL.Query().Get("page") == "1" {
					items = append(items, item, map[string]string{"identifier": other, "name": "Office"})
				}
				assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": items}}))
			}))
			t.Cleanup(srv.Close)
			_, notices, err := runWithInput(t, tt.input, "lb", "load-balancer", "delete", tt.target, "--token=test-token", "--api-base-url", srv.URL)
			require.Equal(t, tt.code, errmap.ExitCode(err), "%v", err)
			if tt.target == lbTestID {
				require.Contains(t, notices, tt.want)
				require.Contains(t, notices, lbTestID)
			} else {
				require.ErrorContains(t, err, tt.want)
				require.ErrorContains(t, err, lbTestID)
				require.ErrorContains(t, err, other)
			}
		})
	}
}

func TestLBUpdateNamedReferences(t *testing.T) {
	const ref = "fedcba9876543210fedcba9876543210"
	for _, tt := range []struct {
		noun, path, existing, newFields string
		flags                           []string
	}{
		{"cluster", "clusters", `{"identifier":"` + lbTestID + `","name":"office","replicas":3,"implementation":"haproxy"}`, `{"frontend_prefixes":"` + ref + `","replicas":3,"implementation":"haproxy"}`, []string{"--frontend-prefixes=shared"}},
		{"cluster-load-balancer", "load_balancers", `{"identifier":"` + lbTestID + `","name":"office"}`, `{"frontend_ips":"` + ref + `","ssl_certificates":"` + ref + `","name":"office"}`, []string{"--frontend-addresses=shared", "--certificates=shared"}},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			target := "/api/LBaaSv2/v1/" + tt.path + ".json/" + lbTestID
			var updated atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				items := []map[string]string{}
				if r.URL.Query().Get("page") == "1" {
					items = append(items, map[string]string{"identifier": ref, "name": "Shared"})
				}
				switch r.URL.Path {
				case "/api/ipam/v1/prefix.json":
					assert.Equal(t, http.MethodGet, r.Method)
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": items}))
				case "/api/ipam/v1/address.json", "/api/LBaaS/v1/ssl.json":
					assert.Equal(t, http.MethodGet, r.Method)
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": items}}))
				case target:
					if r.Method == http.MethodPut {
						var body map[string]json.RawMessage
						assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
						var want map[string]json.RawMessage
						assert.NoError(t, json.Unmarshal([]byte(tt.newFields), &want))
						for k, v := range want {
							assert.JSONEq(t, string(v), string(body[k]), k)
						}
						updated.Store(true)
					} else {
						assert.Equal(t, http.MethodGet, r.Method)
					}
					_, err := w.Write([]byte(tt.existing))
					assert.NoError(t, err)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, append([]string{"lb", tt.noun, "update", lbTestID, "--token=test-token", "--api-base-url", srv.URL}, tt.flags...)...)
			require.NoError(t, err)
			require.True(t, updated.Load())
		})
	}
}
