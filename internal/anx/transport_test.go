package anx

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"
)

func TestDebugRedactsSensitiveQueryValues(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(srv.Close)
	for _, tc := range []struct{ name, query, want string }{
		{"selected keys", "page=2&filter=active&PaSsWoRd=hidden&access_token=hidden&credential=hidden&apiKey=hidden&auth=hidden&secret=hidden&signature=hidden", "page=2"},
		{"malformed query", "page=2&token=hidden&bad=%zz", "?REDACTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var log bytes.Buffer
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, strings.Replace(srv.URL, "://", "://user:hidden@", 1)+"/?"+tc.query, nil)
			require.NoError(t, err)
			transport := Options{Debug: true, Notices: &log, Timeout: time.Second}.transport()
			res, err := transport.RoundTrip(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
			require.Contains(t, log.String(), tc.want)
			require.NotContains(t, log.String(), "hidden")
			require.NotContains(t, log.String(), "user:")
			if tc.name == "selected keys" {
				require.Contains(t, log.String(), "filter=active")
				require.Contains(t, log.String(), "PaSsWoRd=REDACTED")
			}
		})
	}
}

func TestRetryPolicyAndReplay(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, after       string
		streaming, cancel bool
		attempts          int32
		delays            []time.Duration
	}{
		{name: "replay and exhaust", attempts: 4, delays: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}},
		{name: "over budget", after: "11", attempts: 1},
		{name: "remaining budget", after: "6", attempts: 2, delays: []time.Duration{6 * time.Second}},
		{name: "stream cannot replay", streaming: true, attempts: 1},
		{name: "cancel while waiting", after: "10", cancel: true, attempts: 1, delays: []time.Duration{10 * time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				assert.Equal(t, "payload", string(body))
				if tc.after != "" {
					w.Header().Set("Retry-After", tc.after)
				}
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer srv.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var body io.Reader = strings.NewReader("payload")
			if tc.streaming {
				body = io.NopCloser(body)
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, body)
			require.NoError(t, err)
			var delays []time.Duration
			transport := Options{Timeout: time.Second}.transport()
			transport.wait = func(ctx context.Context, d time.Duration) error {
				delays = append(delays, d)
				if tc.cancel {
					cancel()
					return waitForRetry(ctx, d)
				}
				return nil
			}
			res, err := transport.RoundTrip(req)
			if tc.cancel {
				require.ErrorIs(t, err, context.Canceled)
			} else {
				require.NoError(t, err)
				defer func() { require.NoError(t, res.Body.Close()) }()
				require.Equal(t, http.StatusTooManyRequests, res.StatusCode)
			}
			require.Equal(t, tc.attempts, attempts.Load())
			require.True(t, slices.Equal(tc.delays, delays), "got delays %v, want %v", delays, tc.delays)
		})
	}
}
