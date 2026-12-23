package cli_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestStorageKeyExpiryAndSecret(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const url = "https://example.invalid/secret"
	for _, tc := range []struct {
		name, expiry   string
		args           []string
		method, suffix string
		reveal         bool
	}{
		{"create duration", "720h", []string{"create", "--name", "key", "--tenant", id, "--backend", id, "--user", id}, "POST", "", true},
		{"update date", "2027-01-31", []string{"update", id}, "PATCH", "/" + id, false},
		{"past date", "2000-01-01", []string{"update", id}, "", "", false},
		{"get", "", []string{"get", id}, "GET", "/" + id, false},
		{"delete", "", []string{"delete", id, "--yes"}, "DELETE", "/" + id, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{"identifier":"`+id+`","name":"key","secret_url":"`+url+`"}`)
			args := append([]string{"--api-base-url", srv.URL, "--token", "test-token", "-o", "json", "storage", "key"}, tc.args...)
			if tc.expiry != "" {
				args = append(args, "--expires", tc.expiry)
			}
			start := time.Now().UTC().Truncate(time.Second)
			out, notice, err := run(t, args...)
			if tc.method == "" {
				require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
				require.ErrorContains(t, err, "future")
				require.Empty(t, req.method)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.method, req.method)
			require.Equal(t, "/api/object_storage/v2/key"+tc.suffix, req.path)
			if tc.expiry != "" {
				var body map[string]string
				require.NoError(t, json.Unmarshal([]byte(req.body), &body))
				if tc.reveal {
					require.Equal(t, map[string]string{"name": "key", "tenant": id, "backend": id, "user": id, "customer_identifier": "", "expiry_date": body["expiry_date"]}, body)
					expiry, err := time.Parse(time.RFC3339, body["expiry_date"])
					require.NoError(t, err)
					require.WithinDuration(t, start.Add(720*time.Hour), expiry, 5*time.Second)
				} else {
					require.Equal(t, map[string]string{"expiry_date": "2027-01-31T00:00:00Z"}, body)
				}
			} else {
				require.Empty(t, req.body)
			}
			if tc.reveal {
				require.Contains(t, out, url)
				require.Contains(t, notice, "Store")
			} else {
				require.NotContains(t, out, "secret_url")
				require.NotContains(t, out+notice, url)
			}
		})
	}
}
