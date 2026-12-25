package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestWhoami(t *testing.T) {
	isolate(t)
	for _, tt := range []struct {
		name, format, body string
		status, exit       int
	}{
		{"table", "table", `{"first_name":"Ada","last_name":"Lovelace","email":"ada@example.test","organization_name":"Example","identifier":"123","api_access":{"basic":true,"token":"hidden-response-token","signature":"hidden-signature"}}`, 200, 0},
		{"json", "json", `{"first_name":"Ada","api_access":{"token":"hidden-response-token","signature":"hidden-signature"}}`, 200, 0},
		{"yaml", "yaml", `{"first_name":"Ada","api_access":{"token":"hidden-response-token","signature":"hidden-signature"}}`, 200, 0},
		{"tsv", "tsv", `{"first_name":"Ada","api_access":{"token":"hidden-response-token","signature":"hidden-signature"}}`, 200, 0},
		{"auth error", "json", `{"error":{"code":401,"message":"hidden-response-token hidden-signature"}}`, 401, errmap.ExitAuth},
		{"malformed identity", "json", `{"first_name":{"hidden-response-token":true}}`, 200, errmap.ExitError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/core/v1/authentication/me.json" || r.Header.Get("Authorization") != "Token sent-credential" {
					t.Error("unexpected identity request")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			out, notes, err := run(t, "whoami", "--token", "sent-credential", "--api-base-url", srv.URL, "-o", tt.format)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			if tt.exit == 0 {
				require.Contains(t, out, "Ada")
			}
			for _, secret := range []string{"sent-credential", "hidden-response-token", "hidden-signature"} {
				require.NotContains(t, out+notes+errmap.Message(err), secret)
			}
		})
	}
}

func TestLogoutSelectedAccount(t *testing.T) {
	path := isolate(t)
	const body = "token: default-secret\nactive_account: work\naccounts: {work: {token: work-secret, api_base_url: https://work.example}}\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	t.Setenv("ANEXIA_TOKEN", "env-secret")
	out, notes, err := run(t, "logout", "--account", "work")
	require.NoError(t, err)
	require.Contains(t, out+notes, "ANEXIA_TOKEN")
	require.Contains(t, out+notes, "removed saved API token")
	require.NotContains(t, out+notes, "secret")
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, "default-secret", cfg.Token)
	require.Equal(t, "work", cfg.ActiveName())
	require.Equal(t, config.Account{APIBaseURL: "https://work.example"}, cfg.Accounts["work"])
	_, _, err = run(t, "logout")
	require.NoError(t, err)
	_, _, err = run(t, "logout", "--account", "missing")
	require.ErrorIs(t, err, errmap.ErrUsage)
}

func TestWhoamiRejectsMalformedExplicitBaseURL(t *testing.T) {
	isolate(t)
	_, _, err := run(t, "whoami", "--token", "fake", "--api-base-url", ":invalid")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
}

func TestWhoamiSharedTransportAndSelection(t *testing.T) {
	isolate(t)
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), "anexia-cli/") {
			t.Error("missing CLI User-Agent")
		}
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		}
		_, _ = io.WriteString(w, `{"first_name":"Ada","api_access":{"token":"hidden-response-token","signature":"hidden-signature"}}`)
	}))
	defer srv.Close()
	out, notes, err := run(t, "whoami", "--debug", "--token", "sent-credential", "--api-base-url", srv.URL, "-o", "json", "--query", ".first_name")
	require.NoError(t, err)
	require.JSONEq(t, `"Ada"`, out)
	require.EqualValues(t, 2, attempts.Load())
	require.Contains(t, notes, "GET ")
	require.Contains(t, notes, "429")
	for _, secret := range []string{"sent-credential", "hidden-response-token", "hidden-signature"} {
		require.NotContains(t, out+notes, secret)
	}
}
