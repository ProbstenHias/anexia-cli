package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransportAttempts(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"sdk", []string{"location", "list", "--limit", "1"}},
		{"legacy", []string{"storage", "region", "get", id}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "anexia-cli/dev", r.UserAgent())
				w.Header().Set("Content-Type", "application/json")
				if attempts.Add(1) == 1 {
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				if tc.name == "sdk" {
					_, _ = io.WriteString(w, twoLocations)
					return
				}
				_, _ = io.WriteString(w, `{"identifier":"`+id+`","name":"Vienna"}`)
			}))
			defer srv.Close()
			_, notes, err := run(t, append(tc.args, "--token", "fake-secret", "--api-base-url", srv.URL, "--debug", "--timeout", "75ms")...)
			require.NoError(t, err)
			require.GreaterOrEqual(t, attempts.Load(), int32(2))
			require.Contains(t, notes, "429")
			require.Contains(t, notes, "waiting")
			require.Contains(t, notes, "200")
			require.NotContains(t, notes, "fake-secret")
		})
	}
}
