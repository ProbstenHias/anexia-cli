package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShellCompletion(t *testing.T) {
	isolate(t)
	t.Run("output", func(t *testing.T) {
		out, stderr, err := run(t, "__complete", "vm", "list", "--output", "J")
		require.NoError(t, err)
		require.Equal(t, "json\n:4\n", out)
		require.Empty(t, stderr)
	})
	t.Run("location with explicit connection flags", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("page") == "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"loc1","name":"Berlin East","code":"ANX04"}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
		}))
		defer srv.Close()
		out, stderr, err := run(t, "__complete", "location", "get", "--token", "dummy", "--api-base-url", srv.URL, "ber")
		require.NoError(t, err)
		require.Equal(t, "Berlin East\tANX04\n:4\n", out)
		require.Empty(t, stderr)
	})
}
