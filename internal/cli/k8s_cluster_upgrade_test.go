package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestKubernetesClusterUpgrade(t *testing.T) {
	read := request{method: http.MethodGet, path: "/api/kubernetes/v1/cluster.json/c-1"}
	trigger := request{method: http.MethodPost, path: "/api/kubernetes/v2/cluster/c-1/trigger/bump_kubernetes_minor_version"}
	const triggered = "started upgrade of cluster \"demo\" from Kubernetes 1.34 to the next minor version\n"

	tests := []struct {
		name          string
		id            string
		flags         []string
		input         string
		triggerStatus int
		wantRequests  []request
		wantStatus    string
		wantError     string
	}{
		{
			name:          "confirmed",
			id:            "c-1",
			input:         "y\n",
			triggerStatus: http.StatusNoContent,
			wantRequests:  []request{read, trigger},
			wantStatus:    triggered,
		},
		{
			name:          "yes flag",
			id:            "c-1",
			flags:         []string{"--yes"},
			triggerStatus: http.StatusNoContent,
			wantRequests:  []request{read, trigger},
			wantStatus:    triggered,
		},
		{
			name:         "declined",
			id:           "c-1",
			input:        "n\n",
			wantRequests: []request{read},
			wantError:    "canceled",
		},
		{
			name:          "rejected by the Engine",
			id:            "c-1",
			flags:         []string{"--yes"},
			triggerStatus: http.StatusUnprocessableEntity,
			wantRequests:  []request{read, trigger},
			wantError:     `upgrading cluster "c-1"`,
		},
		{
			name:      "identifier that would change the path",
			id:        "c?1",
			flags:     []string{"--yes"},
			wantError: "invalid cluster identifier",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var seen []request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				seen = append(seen, request{method: r.Method, path: r.URL.Path, body: string(body)})
				if r.Method != http.MethodGet {
					w.WriteHeader(tt.triggerStatus)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"identifier":"c-1","name":"demo","version":"1.34"}`)
			}))
			t.Cleanup(srv.Close)

			args := append([]string{"k8s", "cluster", "upgrade", tt.id}, tt.flags...)
			args = append(args, "--token", "tok", "--api-base-url", srv.URL)
			stdout, stderr, err := runWithInput(t, tt.input, args...)

			require.Equal(t, tt.wantRequests, seen)
			require.Empty(t, stdout)
			if tt.wantError != "" {
				require.Error(t, err)
				require.Contains(t, errmap.Message(err), tt.wantError)
				require.NotContains(t, stderr, "triggered")
				return
			}
			require.NoError(t, err)
			require.Contains(t, stderr, tt.wantStatus)
		})
	}
}

func TestK8sClusterSettings(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	var last request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			last = request{method: r.Method, path: r.URL.Path, body: string(body)}
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"identifier":"`+id+`","name":"demo"}`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "k8s", "cluster", "update", id, "--enable-autoscaling=false", "--api-server-allowlist=", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, http.MethodPatch, last.method)
	require.Equal(t, "/api/kubernetes/v2/cluster/"+id, last.path)
	require.JSONEq(t, `{"autoscaling":false,"apiserver_allowlist":""}`, last.body)
}
