package cli_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestDefaultLocation(t *testing.T) {
	isolate(t)
	requests := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/core/v1/location.json":
			if r.URL.Query().Get("page") != "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"default-id","code":"DEFAULT"},{"identifier":"work-id","code":"WORK"},{"identifier":"env-id","code":"ENV"},{"identifier":"flag-id","code":"FLAG"}]}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/vlan/v1/vlan.json":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			location, _ := body["location"].(string)
			requests <- location
			_, _ = io.WriteString(w, `{"identifier":"vlan-id"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/vlan/v1/vlan.json":
			requests <- r.URL.Query().Get("location")
			_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	_, _, err := run(t, "vlan", "create", "--token", "fake", "--api-base-url", srv.URL)
	require.ErrorIs(t, err, errmap.ErrUsage)
	require.ErrorContains(t, err, "ANEXIA_LOCATION")
	_, _, err = run(t, "config", "set", "location", "DEFAULT")
	require.NoError(t, err)
	_, _, err = run(t, "login", "--account", "work", "--token", "fake", "--api-base-url", srv.URL)
	require.NoError(t, err)
	_, _, err = run(t, "config", "set", "location", "WORK", "--account", "work")
	require.NoError(t, err)
	_, _, err = run(t, "config", "set", "token", "fake")
	require.NoError(t, err)
	_, _, err = run(t, "account", "use", "work")
	require.NoError(t, err)
	for _, tt := range []struct {
		name, env, want      string
		envToken, envAccount string
		args                 []string
	}{
		{"active account", "", "work-id", "", "", []string{"create"}},
		{"flag token uses default account", "", "default-id", "", "", []string{"create", "--token", "override"}},
		{"environment token uses default account", "", "default-id", "override", "", []string{"create"}},
		{"environment token ignores unknown environment account", "", "default-id", "override", "missing", []string{"create"}},
		{"account flag beats environment token", "", "work-id", "override", "", []string{"create", "--account", "work"}},
		{"other account", "", "work-id", "", "", []string{"create", "--account", "work"}},
		{"environment wins", "ENV", "env-id", "", "", []string{"create", "--account", "work"}},
		{"explicit wins", "ENV", "flag-id", "", "", []string{"create", "--location", "FLAG"}},
		{"list unfiltered", "ENV", "", "", "", []string{"list"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ANEXIA_LOCATION", tt.env)
			t.Setenv("ANEXIA_TOKEN", tt.envToken)
			t.Setenv("ANEXIA_ACCOUNT", tt.envAccount)
			_, notes, err := run(t, append([]string{"vlan", "--api-base-url", srv.URL}, tt.args...)...)
			require.NoError(t, err)
			require.NotEmpty(t, requests)
			require.Equal(t, tt.want, <-requests)
			if tt.want == "flag-id" || tt.want == "" {
				require.NotContains(t, notes, "default location")
			} else {
				require.Contains(t, notes, "default location")
				require.Contains(t, notes, strings.ToUpper(strings.TrimSuffix(tt.want, "-id")))
			}
		})
	}
}
