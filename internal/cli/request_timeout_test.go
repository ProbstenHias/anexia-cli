package cli_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestRequestTimeout(t *testing.T) {
	for _, tt := range []struct {
		name  string
		args  []string
		delay time.Duration
		slow  bool
	}{
		{"sdk list has a fresh timeout for each page", []string{"location", "list"}, 110 * time.Millisecond, false},
		{"sdk slow page", []string{"location", "list"}, time.Second, true},
		{"generic slow body", []string{"resource", "list"}, time.Second, true},
		{"legacy slow body", []string{"service", "list"}, time.Second, true},
		{"login slow body", []string{"login"}, time.Second, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if tt.slow {
					_, _ = io.WriteString(w, `{"data":`)
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(tt.delay):
				}
				data := `[]`
				if r.URL.Query().Get("page") != "3" {
					data = `[{"identifier":"location-1"}]`
				}
				_, _ = fmt.Fprintf(w, `{"data":{"data":%s}}`, data)
			}))
			defer srv.Close()
			args := append(slices.Clone(tt.args), "--timeout=250ms", "--token=test-token", "--api-base-url="+srv.URL)
			_, _, err := run(t, args...)
			if !tt.slow {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Equal(t, errmap.ExitTimeout, errmap.ExitCode(err))
			require.ErrorContains(t, err, "raise it with --timeout")
		})
	}
}
