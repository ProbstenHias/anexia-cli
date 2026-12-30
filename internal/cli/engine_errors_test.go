package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
		{"generic validation", []string{"storage", "region", "get", id}, 422, 1, `{"error":{"message":"validation failed","validation":{"name":"required"}}}`, "validation failed (422) (name: required)"},
		{"generic validation only", []string{"storage", "region", "get", id}, 422, 1, `{"error":{"validation":{"name":["required","unique"]}}}`, "(name: required; unique)"},
		{"legacy array validation", []string{"tag", "get", id}, 422, 1, `{"error":{"message":"validation failed","validation":{"name":["required","unique"]}}}`, "validation failed (422) (name: required; unique)"},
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

func TestUnknownLengthEngineErrors(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name    string
		args    []string
		stalled bool
	}{
		{"generic", []string{"k8s", "cluster", "get", id}, false},
		{"prefix", []string{"prefix", "get", id}, false},
		{"vm", []string{"vm", "get", id}, false},
		{"stalled", []string{"storage", "region", "get", id}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			status, want, code := http.StatusNotFound, "resource is missing", errmap.ExitNotFound
			if tc.stalled {
				status, want, code = http.StatusUnprocessableEntity, "Unprocessable Entity", errmap.ExitError
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Error(err)
					return
				}
				if tc.stalled {
					<-r.Context().Done()
					return
				}
				_, _ = io.WriteString(w, `{"error":{"code":404,"message":"resource is missing"}}`)
			}))
			defer srv.Close()
			start := time.Now()
			_, _, err := run(t, append(tc.args, "--timeout=2s", "--token=fake-token", "--api-base-url="+srv.URL)...)
			require.Equal(t, code, errmap.ExitCode(err), "%v", err)
			require.Contains(t, errmap.Message(err), want)
			require.Less(t, time.Since(start), time.Second)
		})
	}
}
