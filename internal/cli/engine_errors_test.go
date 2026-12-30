package cli_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestEngineErrorReasons(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name         string
		args         []string
		status, exit int
		body, want   string
	}{
		{"generic bad request", []string{"storage", "region", "get", id}, http.StatusBadRequest, 1, `{"error":{"code":400,"message":"index is required; fake-token"}}`, "index is required"},
		{"generic forbidden", []string{"storage", "region", "get", id}, http.StatusForbidden, 3, `{"error":{"message":"Access denied"}}`, "Access denied (403) (the token lacks permission"},
		{"generic not found", []string{"storage", "region", "get", id}, http.StatusNotFound, 4, `{"error":{"message":"region missing"}}`, "region missing"},
		{"generic conflict", []string{"storage", "region", "get", id}, http.StatusUnprocessableEntity, 1, `{"error":{"message":"already referenced"}}`, "already referenced"},
		{"generic html", []string{"storage", "region", "get", id}, http.StatusUnprocessableEntity, 1, "<html>fake-token</html>", "Unprocessable Entity"},
		{"legacy conflict", []string{"tag", "get", id}, http.StatusUnprocessableEntity, 1, `{"error":{"message":"already referenced"}}`, "already referenced"},
		{"sdk forbidden", []string{"resource", "get", id}, http.StatusForbidden, 3, `{"error":{"message":"Access denied"}}`, "Access denied (403) (the token lacks permission"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			srv, _ := server(t, tc.status, tc.body)
			_, _, err := run(t, append(tc.args, "--token=fake-token", "--api-base-url="+srv.URL)...)
			require.Equal(t, tc.exit, errmap.ExitCode(err))
			require.Contains(t, errmap.Message(err), tc.want)
			require.NotContains(t, errmap.Message(err), "fake-token")
			require.NotContains(t, errmap.Message(err), "<html>")
		})
	}
}
