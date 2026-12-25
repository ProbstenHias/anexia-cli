package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestRawAPI(t *testing.T) {
	isolate(t)
	var calls atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("followed redirect")
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "Token fake-token", r.Header.Get("Authorization"))
		assert.Equal(t, "anexia-cli/dev", r.UserAgent())
		switch r.URL.Path {
		case "/prefix/echo":
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "query-secret", r.URL.Query().Get("password"))
			data, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Equal(t, "request-body", string(data))
			_, _ = io.WriteString(w, "\x00raw\r\n")
		case "/prefix/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "{\"error\":{\"message\":\"Engine says missing\"}}")
		case "/prefix/redirect":
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		case "/prefix/api/100%", "/prefix/percent/%invalid/%61":
			w.WriteHeader(http.StatusNoContent)
		case "/prefix/delete":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	for _, tc := range []struct {
		name                   string
		args                   []string
		input, stdout, message string
		code                   int
		calls                  int32
	}{
		{name: "raw stdin and response", args: []string{"post", "/echo?password=query-secret", "--input=-", "--yes", "-o=yaml", "--debug"}, input: "request-body", stdout: "\x00raw\r\n", calls: 1},
		{name: "engine error", args: []string{"GET", "/missing"}, message: "Engine says missing", code: errmap.ExitNotFound, calls: 1},
		{name: "redirect blocked", args: []string{"GET", "/redirect"}, code: errmap.ExitError, calls: 1},
		{name: "delete declined", args: []string{"DELETE", "/delete"}, input: "n\n", code: errmap.ExitCanceled},
		{name: "delete forced", args: []string{"DELETE", "/delete", "--yes"}, calls: 1},
		{name: "empty input before prompt", args: []string{"POST", "/echo", "--input", ""}, input: "y", code: errmap.ExitUsage, message: "--input"},
		{name: "literal percent", args: []string{"GET", "/api/100%25"}, calls: 1},
		{name: "percent beside nested escape", args: []string{"GET", "/percent/%25invalid/%2561"}, calls: 1},
		{name: "literal percent cannot mask traversal", args: []string{"GET", "/%25/%252e%252e"}, code: errmap.ExitUsage},
		{name: "first pass invalid escape", args: []string{"GET", "/%x"}, code: errmap.ExitUsage},
		{name: "unescaped query space", args: []string{"GET", "/echo?q=two words"}, code: errmap.ExitUsage, message: "%20 or +"},
		{name: "absolute url", args: []string{"GET", other.URL}, code: errmap.ExitUsage},
		{name: "authority", args: []string{"GET", "//user@host/path"}, code: errmap.ExitUsage},
		{name: "nested encoded traversal", args: []string{"GET", "/x/%252e%252e/%252e%252e"}, code: errmap.ExitUsage},
		{name: "encoded backslash", args: []string{"GET", "/%5Cevil"}, code: errmap.ExitUsage},
		{name: "encoded control", args: []string{"GET", "/x?y=%0A"}, code: errmap.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls.Load()
			args := append([]string{"api", "--token=fake-token", "--api-base-url=" + srv.URL + "/prefix"}, tc.args...)
			out, notes, err := runWithInput(t, tc.input, args...)
			require.Equal(t, tc.code, errmap.ExitCode(err), "error: %v", err)
			require.Equal(t, tc.stdout, out)
			require.Equal(t, tc.calls, calls.Load()-before)
			require.NotContains(t, notes, "query-secret")
			require.NotContains(t, notes, "request-body")
			if tc.name == "empty input before prompt" {
				require.Empty(t, notes)
			}
			if tc.message != "" {
				require.Contains(t, errmap.Message(err), tc.message)
			}
		})
	}
}
