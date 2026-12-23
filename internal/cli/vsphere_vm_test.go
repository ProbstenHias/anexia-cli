package cli_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVSphereVMList(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		// The Engine matches whole names, so part of a name needs wildcards.
		{"part of a name", []string{"--name", "web"}, "%web%"},
		{"punctuation stays in the name", []string{"--name", "a&limit=1"}, "%a&limit=1%"},
		{"every vm", nil, "%%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{"data":[{"identifier":"v-1","name":"100-web-1",`+
				`"location_code":"ANX01","ip_v4_primary":"192.0.2.10","tags":"a,b"}]}`)

			stdout, _, err := run(t, append([]string{"vsphere", "vm", "list", "--page", "2", "--limit", "7", "--token", "tok", "--api-base-url", srv.URL}, tt.args...)...)
			require.NoError(t, err)
			require.Equal(t, "/api/vsphere/v1/search/by_name.json", last.path)
			query, err := url.ParseQuery(last.query)
			require.NoError(t, err)
			require.Equal(t, url.Values{"name": {tt.want}, "page": {"2"}, "limit": {"7"}}, query)
			require.Equal(t, "IDENTIFIER   NAME        LOCATION   IPV4         TAGS\n"+
				"v-1          100-web-1   ANX01      192.0.2.10   a,b\n", stdout)
		})
	}
}

func TestVSphereVMDelete(t *testing.T) {
	tests := []struct {
		name, verb, id, input string
		yes                   bool
		status, exit          int
	}{
		{"confirmed", "delete", "v-1?x#%", "y\n", false, http.StatusAccepted, 0},
		{"destroy alias with yes", "destroy", "v-1", "", true, http.StatusAccepted, 0},
		{"not found", "delete", "v-1", "", true, http.StatusNotFound, errmap.ExitNotFound},
		{"declined", "delete", "v-1", "n\n", false, 0, errmap.ExitCanceled},
		{"unusable identifier", "delete", "..", "", true, 0, errmap.ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			status := tt.status
			if status == 0 {
				status = http.StatusAccepted
			}
			srv, last := server(t, status, `{"identifier":"v-1","delete_will_be_executed_at":""}`)
			args := []string{"vsphere", "vm", tt.verb, tt.id, "--token", "tok", "--api-base-url", srv.URL}
			if tt.yes {
				args = append(args, "--yes")
			}
			stdout, stderr, err := runWithInput(t, tt.input, args...)
			if tt.exit == 0 {
				require.NoError(t, err)
				require.Contains(t, stderr, "triggered deletion of vm "+tt.id)
			} else {
				require.Error(t, err)
				require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			}
			require.Empty(t, stdout)
			if !tt.yes {
				require.Contains(t, stderr, "delete vm ")
			}
			if tt.status == 0 {
				require.Empty(t, last.method)
				return
			}
			require.Equal(t, request{method: http.MethodDelete, path: "/api/vsphere/v1/provisioning/vm.json/" + tt.id, query: "delayed=false"}, *last)
		})
	}
}
