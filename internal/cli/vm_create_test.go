package cli_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMCreate(t *testing.T) {
	const base = "/api/vsphere/v1/"
	const id = "0123456789abcdef0123456789abcdef"
	const defaultSecret = `private"password`
	const escapedSecret = `private\"password`
	const script = "#!/bin/sh\n  echo fixture-only\n"
	for _, tt := range []struct {
		name, template, response, progress         string
		flags                                      []string
		exit                                       int
		post                                       bool
		progressStatus, detailsStatus, powerStatus int
		wantError, wantContext                     string
		missingFile, separateTimeout               bool
		postStatus                                 int
		password, echoed, hint                     string
		scriptEcho                                 string
	}{
		{name: "accepts task", template: "Linux", post: true},
		{name: "shows provisioned VM", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"1","vm_identifier":"` + id + `"}`, post: true},
		{name: "failed task", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"-1","errors":["task failure: ` + escapedSecret + `"]}`, post: true, exit: 1, wantError: `task failure: [redacted]`, wantContext: `provisioning started (task "task")`},
		{name: "task temporarily invisible", template: "Linux", flags: []string{"--wait", "--wait-timeout=250ms"}, progressStatus: http.StatusNotFound, post: true, exit: errmap.ExitTimeout, wantError: "wait timeout"},
		{name: "request failure is transient and redacted", template: "Linux", flags: []string{"--wait", "--wait-timeout=250ms"}, progressStatus: http.StatusServiceUnavailable, post: true, exit: errmap.ExitTimeout, wantError: "last check failed: reading provisioning progress"},
		{name: "details read failed", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"1","vm_identifier":"` + id + `"}`, detailsStatus: http.StatusForbidden, post: true, exit: errmap.ExitAuth, wantError: "could not read its details", wantContext: `provisioning started (task "task", VM "` + id + `")`},
		{name: "power read failed", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"1","vm_identifier":"` + id + `"}`, powerStatus: http.StatusForbidden, post: true, exit: errmap.ExitAuth, wantError: "could not read its power state", wantContext: `provisioning started (task "task", VM "` + id + `")`},
		{name: "reads files before remote lookups", template: "Linux", missingFile: true, exit: 1, wantError: "reading --password-file"},
		{name: "POST has a fresh timeout", template: "Linux", flags: []string{"--timeout=600ms"}, separateTimeout: true, post: true},
		{name: "identifier accepts latest build keyword", template: "new", flags: []string{"--build=latest"}, post: true},
		{name: "redacts synchronous error", template: "Linux", response: `{"errors":["` + escapedSecret + `"]}`, post: true, exit: 1, wantError: "the VM may still be created"},
		{name: "definite validation rejection", template: "Linux", postStatus: http.StatusBadRequest, post: true, exit: 1, wantError: "Invalid NIC type ([redacted]); encoded [redacted]"},
		{name: "script without trailing newline", template: "Linux", post: true, exit: 1, scriptEcho: strings.TrimSuffix(script, "\n"), wantError: "Engine details withheld"},
		{name: "one JSON escaped script line", template: "Linux", post: true, exit: 1, scriptEcho: `echo\u0020fixture-only`, wantError: "Engine details withheld"},
		{name: "base64 of trimmed script", template: "Linux", post: true, exit: 1, scriptEcho: base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(script))), wantError: "Engine details withheld"},
		{name: "unescaped ampersand in JSON echo", template: "Linux", postStatus: http.StatusBadRequest, post: true, exit: 1, password: `a"b&c`, echoed: `a\"b&c`, wantError: "Engine details withheld"},
		{name: "unicode JSON echo", template: "Linux", postStatus: http.StatusBadRequest, post: true, exit: 1, password: "päss/word", echoed: `p\u00e4ss\/word`, wantError: "Engine details withheld"}, //nolint:gosec // Synthetic fixture credential.
		{name: "auth hint once", template: "Linux", postStatus: http.StatusForbidden, post: true, exit: errmap.ExitAuth, hint: "--token and ANEXIA_TOKEN override the saved token"},
		{name: "rate limit hint once", template: "Linux", postStatus: http.StatusTooManyRequests, post: true, exit: errmap.ExitRateLimited, hint: "retry later or lower the request rate"},
		{name: "failed lookup", template: "missing", exit: errmap.ExitNotFound},
		{name: "contradictory credentials", template: "Linux", flags: []string{"--ssh-key=-"}, exit: errmap.ExitUsage},
		{name: "selects explicit build", template: "Linux", flags: []string{"--build=b2"}, post: true},
		{name: "canceled task", template: "Linux", flags: []string{"--wait"}, progress: `{"status":"3","progress":100}`, post: true, exit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			secret, echo := defaultSecret, escapedSecret
			if tt.password != "" {
				secret, echo = tt.password, tt.echoed
			}
			escaped, err := json.Marshal(secret)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "password")
			if !tt.missingFile {
				require.NoError(t, os.WriteFile(path, []byte(secret+"\n"), 0o600))
			}
			requests := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if tt.missingFile {
					t.Error("API called before reading local input")
					http.NotFound(w, r)
					return
				}
				var body string
				var status int
				switch r.Method + " " + r.URL.EscapedPath() {
				case "GET " + base + "provisioning/location.json":
					body = `{"data":[]}`
					if r.URL.Query().Get("page") == "1" {
						body = `{"data":[{"id":"loc","code":"ANX01"}]}`
					}
				case "GET " + base + "provisioning/templates.json/loc/templates":
					if tt.separateTimeout {
						time.Sleep(400 * time.Millisecond)
					}
					body = `[{"id":"old","name":"Linux","build":"b2"},{"id":"new","name":"Linux","build":"b10"}]`
				case "GET /api/vlan/v1/vlan.json":
					body = `{"data":{"data":[]}}`
					if r.URL.Query().Get("page") == "1" {
						body = `{"data":{"data":[{"identifier":"` + id + `","name":"LAN"}]}}`
					}
				case "POST " + base + "provisioning/vm.json/loc/templates/new", "POST " + base + "provisioning/vm.json/loc/templates/old":
					status = tt.postStatus
					if status == http.StatusTooManyRequests {
						w.Header().Set("Retry-After", "30")
					}
					wantTemplate := "new"
					if tt.name == "selects explicit build" {
						wantTemplate = "old"
					}
					if r.URL.Path != base+"provisioning/vm.json/loc/templates/"+wantTemplate {
						t.Errorf("unexpected template endpoint %s", r.URL)
					}
					requests <- struct{}{}
					if tt.separateTimeout {
						time.Sleep(400 * time.Millisecond)
					}
					data, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					want := `{"hostname":"web","memory_mb":1536,"cpus":2,"disk_gb":20,"network":[{"nic_type":"virtio","vlan":"` + id + `","ips":["192.0.2.1","2001:db8::1"]}],"dns1":"192.0.2.53","password":` + string(escaped) + `}`
					if tt.scriptEcho != "" {
						want = strings.TrimSuffix(want, "}") + `,"script":"` + base64.StdEncoding.EncodeToString([]byte(script)) + `"}`
					}
					if string(data) != want+"\n" {
						t.Error("provisioning payload mismatch")
					}
					body = tt.response
					if tt.scriptEcho != "" {
						body = fmt.Sprintf(`{"errors":[%q]}`, tt.scriptEcho)
					}
					if body == "" {
						body = `{"identifier":"task","queued":true}`
					}
				case "GET " + base + "provisioning/progress.json/task":
					body = tt.progress
					status = tt.progressStatus
				case "GET " + base + "info.json/" + id + "/info":
					body = `{"name":"web","identifier":"` + id + `"}`
					status = tt.detailsStatus
				case "GET " + base + "powercontrol.json/" + id + "/info":
					body = `"VM_POWER_STATE_POWERED_ON"`
					status = tt.powerStatus
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				if status != 0 {
					w.WriteHeader(status)
					validation, marshalErr := json.Marshal("Invalid NIC type (" + secret + "); encoded " + echo)
					if marshalErr != nil {
						t.Error(marshalErr)
					}
					body = fmt.Sprintf(`{"error":{"code":%d,"message":"Bad Request: Invalid parameters","validation":{"nic_type_invalid":%s}}}`, status, validation)
				}
				_, _ = fmt.Fprint(w, body)
			}))
			defer srv.Close()
			args := []string{"vm", "create", "--name", "web", "--location", "anx01", "--template", tt.template, "--cpus", "2", "--memory", "1.5", "--disk", "20", "--vlan", "lan", "--ip", "192.0.2.1", "--ip", "2001:db8::1", "--dns", "192.0.2.53", "--password-file", path, "-o", "json", "--token", "tok", "--api-base-url", srv.URL}
			if tt.scriptEcho != "" {
				scriptPath := filepath.Join(t.TempDir(), "script")
				require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o600))
				args = append(args, "--script", scriptPath)
			}
			out, notices, err := run(t, append(args, tt.flags...)...)
			message := errmap.Message(err)
			if tt.scriptEcho != "" {
				require.NotContains(t, message, tt.scriptEcho)
			}
			require.NotContains(t, out+notices+message, secret)
			require.NotContains(t, out+notices+message, echo)
			if tt.hint != "" {
				require.Equal(t, 1, strings.Count(message, tt.hint), "%s", message)
			}
			if tt.postStatus == http.StatusBadRequest {
				require.NotContains(t, message, "may still be created")
			}
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
			}
			if tt.wantContext != "" {
				require.ErrorContains(t, err, tt.wantContext)
			}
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
