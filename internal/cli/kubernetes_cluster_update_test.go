package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestKubernetesClusterUpdate(t *testing.T) {
	read := request{method: http.MethodGet, path: "/api/kubernetes/v1/cluster.json/c-1"}
	trigger := request{method: http.MethodPost, path: "/api/kubernetes/v2/cluster/c-1/trigger/bump_kubernetes_minor_version"}
	const triggered = "triggered update of cluster \"demo\" from Kubernetes 1.34 to the next minor version\n"

	tests := []struct {
		name          string
		id            string
		flags         []string
		input         string
		triggerStatus int
		rateLimit     bool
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
		{name: "rate limited trigger stays bodyless", id: "c-1", flags: []string{"--yes"}, triggerStatus: http.StatusNoContent, rateLimit: true, wantRequests: []request{read, trigger, trigger}, wantStatus: triggered},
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
			wantError:     `updating cluster "c-1"`,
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
					if tt.rateLimit && len(seen) == 2 {
						w.Header().Set("Retry-After", "0")
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
					w.WriteHeader(tt.triggerStatus)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"identifier":"c-1","name":"demo","version":"1.34"}`)
			}))
			t.Cleanup(srv.Close)

			args := append([]string{"k8s", "cluster", "update", tt.id}, tt.flags...)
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
