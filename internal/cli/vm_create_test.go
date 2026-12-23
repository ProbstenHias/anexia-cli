package cli_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMCreate(t *testing.T) {
	const base = "/api/vsphere/v1/"
	const id = "0123456789abcdef0123456789abcdef"
	const secret = "private-password"
	for _, tt := range []struct {
		name, template, response, progress string
		flags                              []string
		exit                               int
		post                               bool
	}{
		{name: "accepts task", template: "Linux", post: true},
		{name: "shows provisioned VM", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"1","vm_identifier":"` + id + `"}`, post: true},
		{name: "failed task", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"-1","errors":["` + secret + `"]}`, post: true, exit: 1},
		{name: "redacts synchronous error", template: "Linux", response: `{"errors":["` + secret + `"]}`, post: true, exit: 1},
		{name: "failed lookup", template: "missing", exit: errmap.ExitNotFound},
		{name: "contradictory credentials", template: "Linux", flags: []string{"--ssh-key=-"}, exit: errmap.ExitUsage},
		{name: "selects explicit build", template: "Linux", flags: []string{"--build=b2"}, post: true},
		{name: "canceled task", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"3","progress":100}`, post: true, exit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			path := filepath.Join(t.TempDir(), "password")
			require.NoError(t, os.WriteFile(path, []byte(secret+"\n"), 0o600))
			requests := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				var body string
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + base + "provisioning/location.json":
					body = `{"data":[]}`
					if r.URL.Query().Get("page") == "1" {
						body = `{"data":[{"id":"loc","code":"ANX01"}]}`
					}
				case "GET " + base + "provisioning/templates.json/loc/templates":
					body = `[{"id":"old","name":"Linux","build":"b2"},{"id":"new","name":"Linux","build":"b10"}]`
				case "GET /api/vlan/v1/vlan.json":
					body = `{"data":{"data":[]}}`
					if r.URL.Query().Get("page") == "1" {
						body = `{"data":{"data":[{"identifier":"` + id + `","name":"LAN"}]}}`
					}
				case "POST " + base + "provisioning/vm.json/loc/templates/new", "POST " + base + "provisioning/vm.json/loc/templates/old":
					wantTemplate := "new"
					if tt.name == "selects explicit build" {
						wantTemplate = "old"
					}
					if r.URL.Path != base+"provisioning/vm.json/loc/templates/"+wantTemplate {
						t.Errorf("unexpected template endpoint %s", r.URL)
					}
					requests <- struct{}{}
					data, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					want := `{"hostname":"web","memory_mb":1536,"cpus":2,"disk_gb":20,"network":[{"vlan":"` + id + `","ips":["192.0.2.1","2001:db8::1"]}],"dns1":"192.0.2.53","password":"` + secret + `"}`
					if string(data) != want+"\n" {
						t.Error("provisioning payload mismatch")
					}
					body = tt.response
					if body == "" {
						body = `{"identifier":"task","queued":true}`
					}
				case "GET " + base + "provisioning/progress.json/task":
					body = tt.progress
				case "GET " + base + "info.json/" + id + "/info":
					body = `{"name":"web","identifier":"` + id + `"}`
				case "GET " + base + "powercontrol.json/" + id + "/info":
					body = `"VM_POWER_STATE_POWERED_ON"`
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				_, _ = fmt.Fprint(w, body)
			}))
			defer srv.Close()
			args := []string{"vm", "create", "--name", "web", "--location", "anx01", "--template", tt.template, "--cpus", "2", "--memory", "1.5", "--disk", "20", "--vlan", "lan", "--ip", "192.0.2.1", "--ip", "2001:db8::1", "--dns", "192.0.2.53", "--password-file", path, "-o", "json", "--token", "tok", "--api-base-url", srv.URL}
			out, notices, err := run(t, append(args, tt.flags...)...)
			require.NotContains(t, out+notices+fmt.Sprint(err), secret)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			require.Equal(t, tt.post, len(requests) == 1)
			if tt.exit == 0 && tt.progress != "" {
				require.Contains(t, out, `"name": "web"`)
			}
		})
	}
}

func TestVMCreateRequiresFlags(t *testing.T) {
	isolate(t)
	_, _, err := run(t, "vm", "create")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "required flag")
}
