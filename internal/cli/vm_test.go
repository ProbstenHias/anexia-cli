package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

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
		{"delete later", []string{"delete", id, "--delayed", "--yes"}, []string{"GET info.json/" + id + "/info", "DELETE provisioning/vm.json/" + id + "?delayed=true"}, "started deletion"},
		{"start", []string{"start", id}, []string{"PUT powercontrol.json/" + id + "/on"}, "started"},
		{"graceful stop", []string{"stop", id}, []string{"PUT powercontrol.json/" + id + "/shutdown"}, "started"},
		{"graceful restart", []string{"restart", id}, []string{"PUT powercontrol.json/" + id + "/reboot"}, "started"},
		{"confirmed hard stop", []string{"stop", id, "--force", "--yes"}, []string{"PUT powercontrol.json/" + id + "/hard_shutdown"}, "started"},
		{"confirmed hard restart", []string{"restart", id, "--force", "--yes"}, []string{"PUT powercontrol.json/" + id + "/hard_reboot"}, "started"},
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
					fmt.Fprintf(w, `{"identifier":%q,"task_id":"task"}`, id)
					return
				}
				switch r.URL.Path {
				case base + "search/by_name.json", base + "search/by_tags.json":
					if r.URL.Query().Get("page") == "1" {
						fmt.Fprintf(w, `{"data":[{"identifier":%q,"name":"Web"}]}`, id)
					} else {
						fmt.Fprint(w, `{"data":[]}`)
					}
				case base + "info.json/" + id + "/info", base + "provisioning/vm.json/" + id:
					fmt.Fprintf(w, `{"identifier":%q,"name":"Web"}`, id)
				case base + "powercontrol.json/" + id + "/info":
					fmt.Fprint(w, `"VM_POWER_STATE_POWERED_ON"`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, stderr, err := run(t, append([]string{"--token", "tok", "--api-base-url", srv.URL, "-o", "json", "vm"}, tt.args...)...)
			require.NoError(t, err)
			require.Contains(t, out+stderr, tt.want)
			require.Len(t, requests, len(tt.queries))
			for _, query := range tt.queries {
				require.Equal(t, query, <-requests)
			}
		})
	}
}
