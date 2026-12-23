package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestKubernetesClusterUpdateVersion(t *testing.T) {
	read := request{method: http.MethodGet, path: "/api/kubernetes/v1/cluster.json/c-1"}
	patch := request{method: http.MethodPatch, path: "/api/kubernetes/v2/cluster/c-1", body: `{"version":"1.35"}`}

	tests := []struct {
		name         string
		flags        []string
		input        string
		patchStatus  int
		wantRequests []request
		wantStatus   string
		wantError    string
	}{
		{
			name:         "confirmed",
			flags:        []string{"--version", "1.35"},
			input:        "y\n",
			wantRequests: []request{read, patch},
			wantStatus:   "triggered update of cluster \"demo\" from Kubernetes 1.34 to 1.35, the rollout runs in the background\n",
		},
		{
			name:         "yes flag",
			flags:        []string{"--version", "1.35", "--yes"},
			wantRequests: []request{read, patch},
			wantStatus:   "triggered update of cluster \"demo\" from Kubernetes 1.34 to 1.35, the rollout runs in the background\n",
		},
		{
			name:         "declined",
			flags:        []string{"--version", "1.35"},
			input:        "n\n",
			wantRequests: []request{read},
			wantError:    "canceled",
		},
		{
			name:         "same version",
			flags:        []string{"--version", "1.34", "--yes"},
			wantRequests: []request{read},
			wantError:    `cluster "demo" already has version 1.34`,
		},
		{
			name:      "missing version",
			wantError: "--version is required",
		},
		{
			name:         "rejected by the Engine",
			flags:        []string{"--version", "1.35", "--yes"},
			patchStatus:  http.StatusUnprocessableEntity,
			wantRequests: []request{read, patch},
			wantError:    `updating cluster "c-1"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var seen []request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				seen = append(seen, request{method: r.Method, path: r.URL.Path, body: string(body)})
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"identifier":"c-1","name":"demo","version":"1.34","state":{"id":"0","text":"OK","type":1}}`)
					return
				}
				if tt.patchStatus != 0 {
					w.WriteHeader(tt.patchStatus)
				}
				_, _ = io.WriteString(w, `{"identifier":"c-1","name":"demo","version":{"id":"1.35","title":"1.35"},"state":{"id":"7","title":"Updating Control Plane","type":2}}`)
			}))
			t.Cleanup(srv.Close)

			args := append([]string{"kubernetes", "cluster", "update", "c-1"}, tt.flags...)
			args = append(args, "--token", "tok", "--api-base-url", srv.URL)
			stdout, stderr, err := runWithInput(t, tt.input, args...)

			for i := range seen {
				seen[i].body = strings.TrimSpace(seen[i].body)
			}
			require.Equal(t, tt.wantRequests, seen)
			require.Empty(t, stdout)
			if tt.wantError != "" {
				require.Error(t, err)
				require.Contains(t, errmap.Message(err), tt.wantError)
				return
			}
			require.NoError(t, err)
			require.Contains(t, stderr, tt.wantStatus)
		})
	}
}
