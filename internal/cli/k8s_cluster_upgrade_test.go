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
	read := request{method: http.MethodGet, path: "/api/kubernetes/v1/cluster.json/11111111111111111111111111111111"}
	trigger := request{method: http.MethodPost, path: "/api/kubernetes/v2/cluster/11111111111111111111111111111111/trigger/bump_kubernetes_minor_version"}
	const triggered = "started upgrade of cluster \"demo\" from Kubernetes 1.34 to the next minor version\n"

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
			id:            "11111111111111111111111111111111",
			input:         "y\n",
			triggerStatus: http.StatusNoContent,
			wantRequests:  []request{read, trigger},
			wantStatus:    triggered,
		},
		{
			name:          "yes flag",
			id:            "11111111111111111111111111111111",
			flags:         []string{"--yes"},
			triggerStatus: http.StatusNoContent,
			wantRequests:  []request{read, trigger},
			wantStatus:    triggered,
		},
		{name: "rate limited trigger stays bodyless", id: "11111111111111111111111111111111", flags: []string{"--yes"}, triggerStatus: http.StatusNoContent, rateLimit: true, wantRequests: []request{read, trigger, trigger}, wantStatus: triggered},
		{
			name:         "declined",
			id:           "11111111111111111111111111111111",
			input:        "n\n",
			wantRequests: []request{read},
			wantError:    "canceled",
		},
		{
			name:          "rejected by the Engine",
			id:            "11111111111111111111111111111111",
			flags:         []string{"--yes"},
			triggerStatus: http.StatusUnprocessableEntity,
			wantRequests:  []request{read, trigger},
			wantError:     `upgrading cluster "11111111111111111111111111111111"`,
		},
		{
			name: "unknown name with punctuation",
			id:   "c?1", flags: []string{"--yes"},
			wantRequests: []request{{method: http.MethodGet, path: "/api/kubernetes/v1/cluster.json"}},
			wantError:    `cluster "c?1"`,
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
				if r.URL.Path == "/api/kubernetes/v1/cluster.json" {
					_, err := io.WriteString(w, `{"data":{"data":[]}}`)
					if err != nil {
						t.Error(err)
					}
					return
				}
				_, _ = io.WriteString(w, `{"identifier":"11111111111111111111111111111111","name":"demo","version":"1.34"}`)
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

func TestK8sUpgradeWait(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	var triggered bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost:
			if r.URL.Path != "/api/kubernetes/v2/cluster/"+id+"/trigger/bump_kubernetes_minor_version" {
				t.Errorf("unexpected trigger path %s", r.URL.Path)
			}
			triggered = true
			w.WriteHeader(http.StatusNoContent)
		case triggered:
			if _, err := io.WriteString(w, `{"identifier":"`+id+`","version":"1.35","state":{"id":"0","type":1}}`); err != nil {
				t.Error(err)
			}
		default:
			if _, err := io.WriteString(w, `{"identifier":"`+id+`","name":"demo","version":"1.34","state":{"id":"0","type":1}}`); err != nil {
				t.Error(err)
			}
		}
	}))
	t.Cleanup(srv.Close)
	_, stderr, err := run(t, "k8s", "cluster", "upgrade", id, "--yes", "--wait", "--wait-timeout", "1s", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stderr, "upgraded")
}

func TestK8sUpgradeResolvesClusterNameWithSpaces(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body string
		switch r.URL.Path {
		case "/api/kubernetes/v1/cluster.json":
			body = `{"data":{"data":[{"identifier":"` + id + `","name":"my cluster"}]}}`
			if r.URL.Query().Get("page") == "2" {
				body = `{"data":{"data":[]}}`
			}
		case "/api/kubernetes/v1/cluster.json/" + id:
			body = `{"identifier":"` + id + `","name":"my cluster","version":"1.34"}`
		case "/api/kubernetes/v2/cluster/" + id + "/trigger/bump_kubernetes_minor_version":
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	_, stderr, err := run(t, "k8s", "cluster", "upgrade", "my cluster", "--yes", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stderr, `started upgrade of cluster "my cluster"`)
}
