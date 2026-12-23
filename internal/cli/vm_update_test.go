package cli_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMUpdate(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const vlan = "abcdef0123456789abcdef0123456789"
	const base = "/api/vsphere/v1/"
	for _, tt := range []struct {
		name, expected string
		flags          []string
		exit           int
	}{
		{name: "changes only CPU", flags: []string{"--cpus", "4"}, expected: `{"cpus":4}`},
		{name: "allows reboot with confirmation", flags: []string{"--memory", "2.5", "--allow-reboot", "--yes"}, expected: `{"memory_mb":2560,"force_restart_if_needed":true}`},
		{name: "does not allow reboot without confirmation", flags: []string{"--memory", "2.5", "--allow-reboot"}, exit: errmap.ExitCanceled},
		{name: "adds NIC without removing existing NICs", flags: []string{"--add-vlan", vlan, "--ip", "192.0.2.50"}, expected: `{"network_to_add":[{"nic_type":"vmxnet3","vlan":"` + vlan + `","ips":["192.0.2.50"]}]}`},
		{name: "changes one disk without removing other disks", flags: []string{"--change-disk", "2:25"}, expected: `{"disk_to_change":[{"disk_id":2,"disk_type":"STD1","disk_gb":25}]}`},
		{name: "adds disk", flags: []string{"--add-disk", "30:std1"}, expected: `{"disk_to_add":[{"disk_type":"STD1","disk_gb":30}]}`},
		{name: "explicitly removes a disk", flags: []string{"--delete-disk", "2", "--yes"}, expected: `{"disk_to_delete":[2],"critical_operation_confirmed":true}`},
		{name: "refuses conflicting disk actions", flags: []string{"--change-disk", "2:25", "--delete-disk", "2", "--yes"}, exit: errmap.ExitUsage},
		{name: "refuses shrinking a disk", flags: []string{"--change-disk", "2:15"}, exit: errmap.ExitUsage},
		{name: "refuses IP without VLAN", flags: []string{"--ip", "192.0.2.50"}, exit: errmap.ExitUsage},
		{name: "refuses explicit zero", flags: []string{"--cpus", "0"}, exit: errmap.ExitUsage},
		{name: "requires a change", exit: errmap.ExitUsage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			writes := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				var body string
				switch r.Method + " " + r.URL.Path {
				case "GET " + base + "search/by_name.json":
					if r.URL.Query().Get("name") != "%web%" {
						t.Errorf("unexpected name query: %s", r.URL.RawQuery)
					}
					body = `{"data":[]}`
					if r.URL.Query().Get("page") == "1" {
						body = `{"data":[{"identifier":"` + id + `","name":"Web"}]}`
					}
				case "GET " + base + "info.json/" + id + "/info":
					body = `{"identifier":"` + id + `","name":"Web","location_identifier":"loc","disk_info":[{"disk_id":2,"disk_type":"STD1","disk_gb":20}]}`
				case "GET " + base + "provisioning/disk_type.json/loc":
					body = `[{"id":"STD1"}]`
				case "PUT " + base + "provisioning/vm.json/" + id:
					data, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					writes <- string(data)
					body = `{"identifier":"task"}`
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				_, _ = fmt.Fprint(w, body)
			}))
			defer srv.Close()
			args := []string{"vm", "update", "web", "--token", "tok", "--api-base-url", srv.URL}
			_, notices, err := run(t, append(args, tt.flags...)...)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			if tt.expected == "" {
				require.Empty(t, writes)
				return
			}
			require.Len(t, writes, 1)
			require.Equal(t, tt.expected+"\n", <-writes)
			require.Contains(t, notices, "started")
		})
	}
}
