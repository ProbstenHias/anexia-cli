package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMPowerFailures(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name         string
		args         []string
		status, exit int
		body, poll   string
	}{
		{"stop declined", []string{"stop", id}, 0, errmap.ExitCanceled, "", ""},
		{"HTTP error", []string{"start", id}, http.StatusNotFound, errmap.ExitNotFound, "", ""},
		{"request rejected", []string{"start", id}, http.StatusOK, 1, `{"error":"start failed"}`, ""},
		{"task failed", []string{"start", id, "--wait"}, http.StatusOK, 1, `{"task_id":"task"}`, `{"progress":100,"error":"start failed"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if tt.status == 0 {
					t.Error("unexpected request before confirmation")
					http.NotFound(w, r)
					return
				}
				w.WriteHeader(tt.status)
				if r.Method == http.MethodGet {
					_, _ = fmt.Fprint(w, tt.poll)
					return
				}
				_, _ = fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()
			_, _, err := run(t, append([]string{"--token", "tok", "--api-base-url", srv.URL, "vm"}, tt.args...)...)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			if tt.exit == 1 {
				require.ErrorContains(t, err, "start failed")
			}
		})
	}
}

func TestVMOperations(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const base = "/api/vsphere/v1/"
	for _, tt := range []struct {
		name    string
		args    []string
		queries []string
		want    string
	}{
		{"search by name", []string{"list", "--name", "web", "--limit", "1"}, []string{"GET search/by_name.json?limit=100&name=%25web%25&page=1"}, `"name": "Web"`},
		{"search by tag", []string{"list", "--tag", "prod", "--limit", "1"}, []string{"GET search/by_tags.json?limit=100&page=1&tags=prod"}, `"name": "Web"`},
		{"get by case-insensitive name", []string{"get", "web"}, []string{"GET search/by_name.json?limit=100&name=%25web%25&page=1", "GET search/by_name.json?limit=100&name=%25web%25&page=2", "GET info.json/" + id + "/info", "GET powercontrol.json/" + id + "/info"}, `"power_state": "VM_POWER_STATE_POWERED_ON"`},
		{"delete immediately", []string{"delete", id, "--yes"}, []string{"GET info.json/" + id + "/info", "DELETE provisioning/vm.json/" + id + "?delayed=false"}, "started deletion"},
		{"delete later", []string{"delete", id, "--delayed", "--yes"}, []string{"GET info.json/" + id + "/info", "DELETE provisioning/vm.json/" + id + "?delayed=true"}, "VM will be deleted at 2026-12-24 15:03:12"},
		{"delete already scheduled", []string{"delete", id, "--yes"}, []string{"GET info.json/" + id + "/info", "DELETE provisioning/vm.json/" + id + "?delayed=false"}, "deletion may already be scheduled"},
		{"start", []string{"start", id}, []string{"PUT powercontrol.json/" + id + "/on"}, "started"},
		{"graceful stop", []string{"stop", id, "--yes"}, []string{"PUT powercontrol.json/" + id + "/shutdown"}, "started"},
		{"graceful restart", []string{"restart", id, "--yes"}, []string{"PUT powercontrol.json/" + id + "/reboot"}, "started"},
		{"wait for start", []string{"start", id, "--wait"}, []string{"PUT powercontrol.json/" + id + "/on", "GET powercontrol.json/" + id + "/tasks/task/info"}, "completed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			requests := make(chan string, 8)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.Method + " " + r.URL.RequestURI()[len(base):]
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPut {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body == nil || len(body) != 0 {
						t.Errorf("power payload = %v, error = %v; want {}", body, err)
					}
					_, _ = fmt.Fprintf(w, `{"identifier":%q,"task_id":"task"}`, id)
					return
				}
				switch r.URL.Path {
				case base + "search/by_name.json", base + "search/by_tags.json":
					if r.URL.Query().Get("page") == "1" {
						_, _ = fmt.Fprintf(w, `{"data":[{"identifier":%q,"name":"Web"}]}`, id)
					} else {
						_, _ = fmt.Fprint(w, `{"data":[]}`)
					}
				case base + "info.json/" + id + "/info":
					_, _ = fmt.Fprintf(w, `{"identifier":%q,"name":"Web"}`, id)
				case base + "provisioning/vm.json/" + id:
					switch {
					case tt.name == "delete already scheduled":
						_, _ = fmt.Fprint(w, `{"delete_will_be_executed_at":"2026-12-23 15:03:12","identifier":null}`)
					case r.URL.Query().Get("delayed") == "true":
						_, _ = fmt.Fprint(w, `{"delete_will_be_executed_at":"2026-12-24 15:03:12","identifier":"task"}`)
					default:
						_, _ = fmt.Fprint(w, `{"delete_will_be_executed_at":"2026-12-23 15:03:12","identifier":"task"}`)
					}
				case base + "powercontrol.json/" + id + "/info":
					_, _ = fmt.Fprint(w, `"VM_POWER_STATE_POWERED_ON"`)
				case base + "powercontrol.json/" + id + "/tasks/task/info":
					_, _ = fmt.Fprint(w, `{"progress":100}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, stderr, err := run(t, append([]string{"--token", "tok", "--api-base-url", srv.URL, "-o", "json", "vm"}, tt.args...)...)
			if tt.name == "delete already scheduled" {
				require.Equal(t, errmap.ExitError, errmap.ExitCode(err))
				require.ErrorContains(t, err, tt.want)
				require.NotContains(t, out+stderr, "started deletion")
			} else {
				require.NoError(t, err)
				require.Contains(t, out+stderr, tt.want)
			}
			require.Len(t, requests, len(tt.queries))
			for _, query := range tt.queries {
				require.Equal(t, query, <-requests)
			}
		})
	}
}

func TestVMUpdateVLANHelp(t *testing.T) {
	isolate(t)
	out, _, err := run(t, "vm", "update", "--help")
	require.NoError(t, err)
	require.Regexp(t, `--add-vlan[^\n]*VM must be powered off`, out)
}
