package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestNamedAccountLifecycle(t *testing.T) {
	path := isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token named-secret-value" {
			t.Error("wrong credential")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	require.NoError(t, os.WriteFile(path, []byte("token: default-secret-value\napi_base_url: http://127.0.0.1:1\n"), 0o600))
	_, _, err := run(t, "login", "--account", "work", "--token", "named-secret-value", "--api-base-url", srv.URL)
	require.NoError(t, err)
	for _, args := range [][]string{{"account", "list"}, {"config", "view"}} {
		for _, format := range []string{"table", "json", "yaml", "tsv"} {
			out, _, err := run(t, append(args, "-o", format)...)
			require.NoError(t, err)
			require.Contains(t, out, "work")
			require.NotContains(t, out, "secret-value")
		}
	}
	_, _, err = run(t, "account", "use", "work")
	require.NoError(t, err)
	_, _, err = run(t, "location", "list")
	require.NoError(t, err)
	_, _, err = run(t, "location", "list", "--account", "missing")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "default, work")
	require.NotContains(t, err.Error(), "invalid usage: invalid usage:")
	_, _, err = run(t, "location", "list", "--account", "work", "--token", "other")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	out, _, err := run(t, "config", "get", "token")
	require.NoError(t, err)
	require.Contains(t, out, "****")
	require.NotContains(t, out, "secret-value")
	_, _, err = run(t, "config", "set", "active_account", "work")
	require.NoError(t, err)
	_, _, err = runWithInput(t, "no\n", "account", "remove", "work")
	require.ErrorIs(t, err, errmap.ErrCanceled)
	out, _, err = runWithInput(t, "yes\n", "account", "remove", "work")
	require.NoError(t, err)
	require.Contains(t, out, "default")
}

func TestConfigAccountSelection(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path, []byte("token: default-secret-value\naccounts: {work: {token: work-secret-value, api_base_url: https://work.example}}\n"), 0o600))
	t.Setenv("ANEXIA_ACCOUNT", "work")
	out, _, err := run(t, "config", "get", "api_base_url")
	require.NoError(t, err)
	require.Empty(t, strings.TrimSpace(out))
	out, _, err = run(t, "config", "get", "api_base_url", "--account", "work")
	require.NoError(t, err)
	require.Equal(t, "https://work.example\n", out)
	_, _, err = run(t, "config", "set", "token", "changed-secret-value", "--account", "work")
	require.NoError(t, err)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, "default-secret-value", cfg.Token)
	require.Equal(t, "changed-secret-value", cfg.Accounts["work"].Token)
	_, _, err = run(t, "config", "set", "token", "other", "--account", "missing")
	require.ErrorIs(t, err, errmap.ErrUsage)
	require.ErrorContains(t, err, "default, work")
	require.NotContains(t, err.Error(), "invalid usage: invalid usage:")
}

func TestRecoverMissingActiveAccount(t *testing.T) {
	path := isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	for _, tt := range []struct {
		name      string
		args      []string
		wantError bool
	}{
		{"list", []string{"account", "list"}, false},
		{"use", []string{"account", "use", "default"}, false},
		{"config set", []string{"config", "set", "active_account", "default"}, false},
		{"explicit login", []string{"login", "--account", "new", "--token", "fake"}, false},
		{"explicit token", []string{"location", "list", "--token", "fake"}, false},
		{"explicit account", []string{"location", "list", "--account", "default"}, false},
		{"implicit login", []string{"login", "--token", "fake"}, true},
		{"implicit location list", []string{"location", "list"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, []byte("active_account: missing\ntoken: fake\napi_base_url: "+srv.URL+"\n"), 0o600))
			_, _, err := run(t, append(tt.args, "--api-base-url", srv.URL)...)
			if tt.wantError {
				require.ErrorIs(t, err, errmap.ErrUsage)
				require.ErrorContains(t, err, "active_account")
				require.ErrorContains(t, err, "account use")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestInvalidStoredAccountNameReportsConfigPath(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path, []byte("accounts: {'bad name': {}}\n"), 0o600))
	_, _, err := run(t, "account", "list")
	require.Equal(t, errmap.ExitError, errmap.ExitCode(err))
	require.ErrorContains(t, err, path)
}

func TestAccountOutputSelectionAndRawAPI(t *testing.T) {
	path := isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token work-secret" {
			t.Error("wrong account credential")
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	require.NoError(t, config.Save(path, config.Config{Accounts: map[string]config.Account{"work": {Token: "work-secret", APIBaseURL: srv.URL}}}))
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"account list", []string{"account", "list", "--columns", "name", "--no-headers"}, "default\nwork\n"},
		{"config view", []string{"config", "view", "-o", "json", "--query", `.accounts.work.token`}, `"*******cret"` + "\n"},
		{"config get", []string{"config", "get", "token", "--account", "work", "-o", "json", "--query", ".value"}, `"*******cret"` + "\n"},
		{"raw API", []string{"api", "GET", "/test", "--account", "work"}, `{"ok":true}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := run(t, tt.args...)
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}
