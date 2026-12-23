package cli_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

type brokenStorageNotice struct{}

func (brokenStorageNotice) Write([]byte) (int, error) { return 0, errors.New("stderr unavailable") }

func TestStorageKeySurvivesBrokenNotice(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const fixtureURL = "https://example.invalid/secret"
	srv, req := server(t, 200, `{"name":"key","secret_url":"`+fixtureURL+`"}`)
	var out bytes.Buffer
	cmd := cli.NewRootCommand(cli.Deps{Stdout: &out, Stderr: brokenStorageNotice{}})
	cmd.SetOut(&out)
	cmd.SetErr(brokenStorageNotice{})
	cmd.SetArgs([]string{"--api-base-url", srv.URL, "--token", "test-token", "-o", "json", "storage", "key", "create", "--name", "key", "--tenant", id, "--user", id, "--backend", id})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "POST", req.method)
	require.Contains(t, out.String(), fixtureURL)
}

func TestStorageCreateRejectsFlagsBeforeRequest(t *testing.T) {
	for _, tc := range []struct{ noun, flag string }{
		{"bucket", "--customer"}, {"user", "--reseller"}, {"key", "--share"},
	} {
		t.Run(tc.noun+tc.flag, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `[]`)
			_, _, err := run(t, "--api-base-url", srv.URL, "--token", "test-token", "storage", tc.noun, "create", tc.flag+"=false")
			require.Empty(t, req.method)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, "unknown flag: "+tc.flag)
		})
	}
}

func TestStorageUpdateRejectsInvalidValuesBeforeRequest(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, args := range [][]string{
		{"user", "update", id, "--full-name="},
		{"bucket", "update", id, "--object-lock-lifetime=36h"},
	} {
		t.Run(args[0], func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{}`)
			_, _, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "test-token", "storage"}, args...)...)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err), "%v", err)
			require.Empty(t, req.method)
		})
	}
}
