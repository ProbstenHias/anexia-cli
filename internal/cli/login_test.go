package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestLogin(t *testing.T) {
	const token = "new-secret-token"
	for _, tt := range []struct {
		name      string
		status    int
		existing  bool
		override  bool
		flagToken bool
	}{
		{name: "save verified token", status: http.StatusOK},
		{name: "retain stored base URL", status: http.StatusOK, existing: true},
		{name: "save verified override", status: http.StatusOK, existing: true, override: true},
		{name: "use explicit token instead of stdin", status: http.StatusOK, flagToken: true},
		{name: "report HTTP failure", status: http.StatusBadGateway},
		{name: "do not create on rejection", status: http.StatusUnauthorized},
		{name: "do not overwrite on rejection", status: http.StatusUnauthorized, existing: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := isolate(t)
			seen := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/core/v1/location.json" || r.URL.Query().Get("limit") != "1" || r.Header.Get("Authorization") != "Token "+token {
					t.Error("unexpected verification request")
				}
				select {
				case seen <- struct{}{}:
				default:
					t.Error("multiple verification requests")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				if tt.status == http.StatusOK {
					_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
				} else {
					_, _ = io.WriteString(w, `{"message":"rejected `+token+`"}`)
				}
			}))
			defer srv.Close()
			args := []string{"login"}
			before := config.Config{Token: "previous-token", APIBaseURL: srv.URL}
			input := token + "\n"
			if tt.override {
				before.APIBaseURL = "http://127.0.0.1:1"
				args = append(args, "--api-base-url", srv.URL)
			}
			if tt.flagToken {
				args = append(args, "--token", token+"\r\n")
				input = "ignored-stdin-token"
			}
			if tt.existing {
				require.NoError(t, config.Save(path, before))
			} else {
				args = append(args, "--api-base-url", srv.URL)
			}
			out, notes, err := runWithInput(t, input, args...)
			require.Len(t, seen, 1)
			require.NotContains(t, out+notes+errmap.Message(err), token)
			require.NotContains(t, errmap.Message(err), "rejected")
			if tt.status == http.StatusOK {
				require.NoError(t, err)
				saved, loadErr := config.Load(path)
				require.NoError(t, loadErr)
				require.Equal(t, token, saved.Token)
				require.Equal(t, srv.URL, saved.APIBaseURL)
				return
			}
			if tt.status == http.StatusUnauthorized {
				require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
				require.NotContains(t, errmap.Message(err), "anexia login")
			} else {
				require.ErrorContains(t, err, "502 Bad Gateway")
			}
			if tt.existing {
				saved, loadErr := config.Load(path)
				require.NoError(t, loadErr)
				require.Equal(t, before, saved)
			} else {
				_, statErr := os.Stat(path)
				require.ErrorIs(t, statErr, os.ErrNotExist)
			}
		})
	}
}

func TestLoginRejectsEmptyTokenInsteadOfUsingOtherSources(t *testing.T) {
	isolate(t)
	t.Setenv("ANEXIA_TOKEN", "environment-token")
	for _, args := range [][]string{{"login", "--token="}, {"login"}} {
		input := ""
		if len(args) > 1 {
			input = "stdin-token"
		}
		_, _, err := runWithInput(t, input, append(args, "--api-base-url", "http://127.0.0.1:1")...)
		require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	}
}

func TestLoginReportsTransportFailure(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, _, err := runWithInput(t, "secret\n", "login", "--api-base-url", srv.URL)
	require.ErrorContains(t, err, "connection refused")
	require.NotContains(t, errmap.Message(err), "secret")
}

func TestLoginAccountEnvironmentSelection(t *testing.T) {
	path := isolate(t)
	t.Setenv("ANEXIA_ACCOUNT", "env-work")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	for _, name := range []string{"env-work", "flag-work"} {
		args := []string{"login", "--token", "fake", "--api-base-url", srv.URL}
		if name == "flag-work" {
			args = append(args, "--account", name)
		}
		_, notes, err := run(t, args...)
		require.NoError(t, err)
		cfg, err := config.Load(path)
		require.NoError(t, err)
		require.Empty(t, cfg.Token)
		require.Equal(t, "fake", cfg.Accounts[name].Token)
		require.Contains(t, notes, name)
	}
}
