package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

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
