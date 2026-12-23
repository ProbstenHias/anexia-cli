package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVMReferences(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"templates by code", []string{"template", "list", "--location", "anx01"}, `"build": "b2"`},
		{"newest template by name", []string{"template", "get", "LINUX", "--location", "anx01"}, `"build": "b10"`},
		{"specific template build", []string{"template", "get", "Linux", "--build", "b2", "--location", "anx01"}, `"build": "b2"`},
		{"cpu types", []string{"cpu-type", "list"}, `"id": "standard"`},
		{"nic types", []string{"nic-type", "list"}, `"virtio"`},
		{"free IPs", []string{"free-ip", "list", "--location", "anx01", "--vlan", id}, `"text": "192.0.2.10"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}
				switch r.URL.EscapedPath() {
				case "/api/vsphere/v1/provisioning/location.json":
					if r.URL.Query().Get("page") == "1" {
						_, _ = fmt.Fprint(w, `{"data":[{"id":"location id","code":"ANX01"}]}`)
					} else {
						_, _ = fmt.Fprint(w, `{"data":[]}`)
					}
				case "/api/vsphere/v1/provisioning/templates.json/location%20id/templates":
					_, _ = fmt.Fprint(w, `[{"id":"linux-new","name":"Linux","build":"b10"},{"id":"linux-old","name":"Linux","build":"b2"}]`)
				case "/api/vsphere/v1/provisioning/cpu_performance_type.json":
					_, _ = fmt.Fprint(w, `[{"id":"standard"}]`)
				case "/api/vsphere/v1/provisioning/nic_type.json":
					_, _ = fmt.Fprint(w, `["virtio"]`)
				case "/api/vsphere/v1/provisioning/ips.json/location%20id/" + id:
					_, _ = fmt.Fprint(w, `{"data":[{"text":"192.0.2.10"}]}`)
				default:
					t.Errorf("unexpected URL %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, _, err := run(t, append([]string{"--token", "tok", "--api-base-url", srv.URL, "-o", "json", "vm"}, tt.args...)...)
			require.NoError(t, err)
			require.Contains(t, out, tt.want)
		})
	}
}
