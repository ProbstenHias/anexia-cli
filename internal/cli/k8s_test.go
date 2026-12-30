package cli_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestKubernetesHelpListsResourcesAndVerbs(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t, "kubernetes")
	require.NoError(t, err)
	require.Contains(t, stdout, "cluster")
	require.Contains(t, stdout, "node-pool")

	tests := []struct {
		name       string
		args       []string
		wantUpdate bool
	}{
		{name: "cluster", args: []string{"k8s", "cluster"}, wantUpdate: true},
		{name: "node-pool", args: []string{"k8s", "node-pool"}, wantUpdate: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, err := run(t, tt.args...)
			require.NoError(t, err)
			for _, verb := range []string{"list", "get", "create", "delete"} {
				require.Contains(t, stdout, verb)
			}
			require.Equal(t, tt.wantUpdate, strings.Contains(stdout, "update"))
		})
	}
}

func TestKubernetesClusterCreateFlags(t *testing.T) {
	tests := []struct {
		name        string
		flags       []string
		wantError   string
		wantFields  map[string]any
		absentField string
	}{
		{name: "missing allowlist", flags: []string{"--name", "demo", "--location", "11111111111111111111111111111111"}, wantError: `required flag(s) "api-server-allowlist"`},
		{name: "missing name", flags: []string{"--api-server-allowlist", "192.0.2.0/24", "--location", "11111111111111111111111111111111"}, wantError: `required flag(s) "name"`},
		{name: "missing location", flags: []string{"--name", "demo", "--api-server-allowlist", "192.0.2.0/24"}, wantError: `--location is required`},
		{
			name: "payload",
			flags: []string{
				"--name", "demo", "--location", "11111111111111111111111111111111", "--version", "1.29",
				"--needs-service-vms=false", "--enable-nat-gateways", "--enable-lbaas=false", "--enable-autoscaling",
				"--internal-ipv4-prefix", "22222222222222222222222222222222", "--external-ipv4-prefix", "33333333333333333333333333333333", "--external-ipv6-prefix", "44444444444444444444444444444444",
				"--api-server-allowlist", "10.0.0.0/8 192.0.2.0/24",
			},
			wantFields: map[string]any{
				"name":                        "demo",
				"location":                    "11111111111111111111111111111111",
				"version":                     "1.29",
				"needs_service_vms":           false,
				"enable_nat_gateways":         true,
				"enable_lbaas":                false,
				"autoscaling":                 true,
				"internal_ipv4_prefix":        "22222222222222222222222222222222",
				"manage_internal_ipv4_prefix": false,
				"external_ipv4_prefix":        "33333333333333333333333333333333",
				"manage_external_ipv4_prefix": false,
				"external_ipv6_prefix":        "44444444444444444444444444444444",
				"manage_external_ipv6_prefix": false,
				"apiserver_allowlist":         "10.0.0.0/8 192.0.2.0/24",
			},
		},
		{
			name:        "engine defaults for omitted booleans",
			flags:       []string{"--api-server-allowlist", "192.0.2.0/24", "--name", "demo", "--location", "11111111111111111111111111111111"},
			absentField: "needs_service_vms",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{"identifier":"c-1","name":"demo"}`)
			args := append([]string{"k8s", "cluster", "create"}, tt.flags...)
			args = append(args, "--token", "tok", "--api-base-url", srv.URL)
			_, _, err := run(t, args...)
			if tt.wantError != "" {
				require.Error(t, err)
				require.Contains(t, errmap.Message(err), tt.wantError)
				require.Empty(t, last.method)
				return
			}

			require.NoError(t, err)
			var body map[string]any
			require.NoError(t, json.Unmarshal([]byte(last.body), &body))
			for field, want := range tt.wantFields {
				require.Equal(t, want, body[field], "field %s: got %v, want %v", field, body[field], want)
			}
			if tt.absentField != "" {
				_, present := body[tt.absentField]
				require.False(t, present, "field %s: got present, want absent", tt.absentField)
			}
		})
	}
}

func TestKubernetesCreateResolvesPlacementLocation(t *testing.T) {
	for _, tt := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"saved code", nil, "default-id"},
		{"explicit name", []string{"--location", "Vienna"}, "vienna-id"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			_, _, err := run(t, "config", "set", "location", "ANX01")
			require.NoError(t, err)
			posted := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/api/core/v1/location.json":
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"default-id","code":"ANX01"},{"identifier":"vienna-id","name":"Vienna"}]}}`)
						return
					}
					_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
				case r.Method == http.MethodPost:
					var body struct {
						Location string `json:"location"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					posted <- body.Location
					_, _ = io.WriteString(w, `{"identifier":"c-1"}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			_, _, err = run(t, append([]string{"k8s", "cluster", "create", "--name", "demo", "--api-server-allowlist", "192.0.2.0/24", "--token", "tok", "--api-base-url", srv.URL}, tt.flags...)...)
			require.NoError(t, err)
			require.Len(t, posted, 1)
			require.Equal(t, tt.want, <-posted)
		})
	}
}

func TestKubernetesNodePoolCreateFlags(t *testing.T) {
	base := []string{"--name", "workers", "--cluster", "11111111111111111111111111111111", "--cpus", "4", "--memory", "4", "--disk", "20"}
	tests := []struct {
		name      string
		flags     []string
		wantError string
		want      map[string]any
	}{
		{name: "missing name", flags: withoutFlag(base, "--name"), wantError: `required flag(s) "name"`},
		{name: "missing cluster", flags: withoutFlag(base, "--cluster"), wantError: `required flag(s) "cluster"`},
		{name: "cpus below range", flags: replaceFlag(base, "--cpus", "0"), wantError: "--cpus must be between 1 and 16"},
		{name: "cpus above range", flags: replaceFlag(base, "--cpus", "17"), wantError: "--cpus must be between 1 and 16"},
		{name: "memory below range", flags: replaceFlag(base, "--memory", "1"), wantError: "--memory must be between 2 and 64"},
		{name: "memory above range", flags: replaceFlag(base, "--memory", "65"), wantError: "--memory must be between 2 and 64"},
		{name: "disk below range", flags: replaceFlag(base, "--disk", "19"), wantError: "--disk must be between 20 and 1600"},
		{name: "disk above range", flags: replaceFlag(base, "--disk", "1601"), wantError: "--disk must be between 20 and 1600"},
		{
			name:  "payload",
			flags: append(append([]string{}, base...), "--replicas", "3"),
			want: map[string]any{
				"name":      "workers",
				"cluster":   "11111111111111111111111111111111",
				"cpus":      float64(4),
				"memory":    float64(4 << 30),
				"disk_size": float64(20 << 30),
				"replicas":  float64(3),
			},
		},
		{
			name:  "replicas omitted for engine default",
			flags: base,
			want:  map[string]any{},
		},
		{
			name:  "zero replicas is sent",
			flags: append(append([]string{}, base...), "--replicas", "0"),
			want:  map[string]any{"replicas": float64(0)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{"identifier":"np-1","name":"workers"}`)
			args := append([]string{"k8s", "node-pool", "create"}, tt.flags...)
			args = append(args, "--token", "tok", "--api-base-url", srv.URL)
			_, _, err := run(t, args...)
			if tt.wantError != "" {
				require.Error(t, err)
				require.Contains(t, errmap.Message(err), tt.wantError)
				require.Empty(t, last.method)
				return
			}

			require.NoError(t, err)
			var body map[string]any
			require.NoError(t, json.Unmarshal([]byte(last.body), &body))
			for field, want := range tt.want {
				require.Equal(t, want, body[field], "field %s: got %v, want %v", field, body[field], want)
			}
			if tt.name == "replicas omitted for engine default" {
				_, present := body["replicas"]
				require.False(t, present, "field replicas: got present, want absent")
			}
		})
	}
}

func TestKubernetesListColumns(t *testing.T) {
	tests := []struct {
		name string
		args []string
		body string
		want string
	}{
		{
			name: "cluster partial objects",
			args: []string{"k8s", "cluster", "list", "--limit", "2"},
			body: `{"data":{"data":[{"identifier":"11111111111111111111111111111111","name":"demo"},{"identifier":"c-2","name":"other"}]}}`,
			want: "demo\t11111111111111111111111111111111\nother\tc-2\n",
		},
		{
			name: "node pool partial objects",
			args: []string{"k8s", "node-pool", "list", "--limit", "2"},
			body: `{"data":{"data":[{"identifier":"np-1","name":"workers"},{"identifier":"np-2","name":"other"}]}}`,
			want: "workers\tnp-1\nother\tnp-2\n",
		},
		{name: "disk partial objects", args: []string{"k8s", "node-pool", "disk", "list", "--node-pool", "11111111111111111111111111111111", "--limit", "1"}, body: `{"data":{"data":[{"identifier":"disk-1","name":"data"}]}}`, want: "data\tdisk-1\n"},
		{name: "network partial objects", args: []string{"k8s", "node-pool", "network", "list", "--node-pool", "11111111111111111111111111111111", "--limit", "1"}, body: `{"data":{"data":[{"identifier":"net-1","name":"private"}]}}`, want: "private\tnet-1\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, _ := server(t, http.StatusOK, tt.body)
			args := append(append([]string{}, tt.args...), "-o", "tsv", "--no-headers", "--token", "tok", "--api-base-url", srv.URL)
			stdout, _, err := run(t, args...)
			require.NoError(t, err)
			require.Equal(t, tt.want, stdout, "got %q, want %q", stdout, tt.want)
			stdout, _, err = run(t, append(append([]string{}, tt.args...), "-o", "json", "--token", "tok", "--api-base-url", srv.URL)...)
			require.NoError(t, err)
			var fixture struct {
				Data struct{ Data json.RawMessage }
			}
			require.NoError(t, json.Unmarshal([]byte(tt.body), &fixture))
			require.JSONEq(t, string(fixture.Data.Data), stdout)
		})
	}
}

func TestKubernetesNodePoolClusterFilter(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{"data":{"data":[]}}`)

	_, _, err := run(t, "k8s", "node-pools", "list", "--cluster", "11111111111111111111111111111111", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	query, err := url.ParseQuery(last.query)
	require.NoError(t, err)
	require.Equal(t, "cluster=11111111111111111111111111111111", query.Get("filters"))
}

func TestKubernetesKubeconfigOperations(t *testing.T) {
	tests := []struct {
		name       string
		responses  []string
		args       []string
		wantOutput string
		wantPath   string
		wantMethod string
	}{
		{
			name:       "existing config",
			responses:  []string{`{"identifier":"11111111111111111111111111111111","kubeconfig":"apiVersion: v1\n"}`},
			args:       []string{"k8s", "kubeconfig", "get", "11111111111111111111111111111111"},
			wantOutput: "apiVersion: v1\n",
		},
		{
			name:       "request rule then poll",
			responses:  []string{`{"identifier":"11111111111111111111111111111111"}`, `{}`, `{"identifier":"11111111111111111111111111111111","kubeconfig":"config"}`},
			args:       []string{"k8s", "kubeconfig", "get", "11111111111111111111111111111111", "--wait-timeout", "7s"},
			wantOutput: "config",
			wantPath:   "/api/kubernetes/v2/cluster/11111111111111111111111111111111/trigger/request_kubeconfig",
			wantMethod: http.MethodPost,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var mu sync.Mutex
			var seen []request
			index := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				var body []byte
				if r.Body != nil {
					body, _ = io.ReadAll(r.Body)
				}
				seen = append(seen, request{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body)})
				response := tt.responses[index]
				index++
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, response)
			}))
			t.Cleanup(srv.Close)

			args := append(append([]string{}, tt.args...), "--token", "tok", "--api-base-url", srv.URL)
			stdout, _, err := run(t, args...)
			require.NoError(t, err)
			require.Equal(t, tt.wantOutput, stdout, "got %q, want %q", stdout, tt.wantOutput)
			if tt.wantPath != "" {
				require.Len(t, seen, len(tt.responses))
				found := false
				for _, request := range seen {
					if request.path == tt.wantPath && request.method == tt.wantMethod {
						found = true
						break
					}
				}
				require.True(t, found, "got requests %v, want %s %s", seen, tt.wantMethod, tt.wantPath)
			}
		})
	}
}

func withoutFlag(flags []string, name string) []string {
	result := make([]string, 0, len(flags))
	for i := 0; i < len(flags); i++ {
		if flags[i] == name {
			i++
			continue
		}
		result = append(result, flags[i])
	}
	return result
}

func replaceFlag(flags []string, name, value string) []string {
	result := append([]string{}, flags...)
	for i := range result {
		if result[i] == name && i+1 < len(result) {
			result[i+1] = value
		}
	}
	return result
}
