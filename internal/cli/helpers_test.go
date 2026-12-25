package cli_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

// isolate points config discovery at an empty temporary directory so tests
// never read the developer's real config file or environment.
func isolate(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	t.Setenv("ANEXIA_CONFIG", path)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("ANEXIA_TOKEN", "")
	t.Setenv("ANEXIA_ACCOUNT", "")
	t.Setenv("ANEXIA_LOCATION", "")
	t.Setenv("ANEXIA_API_BASE_URL", "")

	return path
}

// run executes the root command and returns stdout, stderr, and the error.
func run(t *testing.T, args ...string) (stdoutText, stderrText string, err error) {
	t.Helper()

	return runWithInput(t, "", args...)
}

// runWithInput is run with stdin wired up, for the confirmation prompts.
func runWithInput(t *testing.T, input string, args ...string) (stdoutText, stderrText string, err error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cmd := cli.NewRootCommand(cli.Deps{Stdout: &stdout, Stderr: &stderr})
	cmd.SetArgs(args)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(input))

	err = cmd.Execute()

	return stdout.String(), stderr.String(), err
}

// server serves a canned JSON body on any path and records the last request.
//
// Only the last request survives, so this is for single-request commands. A
// test that needs to assert on several requests must use its own handler
// appending to a slice, or it will pass while later requests go unchecked.
func server(t *testing.T, status int, body string) (srv *httptest.Server, last *request) {
	t.Helper()

	seen := request{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.path = r.URL.Path
		seen.query = r.URL.RawQuery
		seen.method = r.Method

		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			seen.body = string(raw)
		}

		w.Header().Set("Content-Type", "application/json")
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "0")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv, &seen
}

// request captures what the CLI sent, so tests can assert on the wire format.
type request struct {
	method string
	path   string
	query  string
	body   string
}
