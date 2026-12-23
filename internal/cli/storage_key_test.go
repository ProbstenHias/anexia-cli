package cli_test

import (
	"encoding/json"
	"strings"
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
		{"create duration", "720h", []string{"create", "--tenant", id, "--backend", id, "--user", id}, "POST", "", true},
		{"create date", time.Now().UTC().AddDate(0, 1, 0).Format(time.DateOnly), []string{"create", "--tenant", id, "--backend", id, "--user", id, "--description="}, "POST", "", true},
		{"past date", "2000-01-01", []string{"create", "--tenant", id, "--backend", id, "--user", id}, "", "", false},
		{"update description", "", []string{"update", id, "--description="}, "PATCH", "/" + id, false},
		{"get", "", []string{"get", id}, "GET", "/" + id, false},
		{"delete", "", []string{"delete", id, "--yes"}, "DELETE", "/" + id, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{"identifier":"`+id+`","name":"key","secret":"`+url+`","secret_url":"https://example.invalid/fallback"}`)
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
				expected := map[string]string{"name": "key", "tenant": id, "backend": id, "user": id, "expiry_date": body["expiry_date"]}
				if tc.name == "create date" {
					expected["description"] = ""
					require.Equal(t, tc.expiry+"T00:00:00Z", body["expiry_date"])
				} else {
					expiry, err := time.Parse(time.RFC3339, body["expiry_date"])
					require.NoError(t, err)
					require.WithinDuration(t, start.Add(720*time.Hour), expiry, 5*time.Second)
				}
				require.Equal(t, expected, body)
			} else if tc.method == "PATCH" {
				require.JSONEq(t, `{"description":""}`, req.body)
			} else {
				require.Empty(t, req.body)
			}
			if tc.reveal {
				require.Contains(t, out, url)
				require.Contains(t, notice, "Store")
			} else {
				require.NotContains(t, out, "secret_url")
				require.NotContains(t, out+notice, url)
				require.NotContains(t, out+notice, "example.invalid/fallback")
			}
		})
	}
}

func TestStorageKeyTable(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const fixture = `{"identifier":"` + id + `","name":"****************VFD6","description":"backup","user":{"identifier":"user-id","name":"alice"},"expiry_date":"2027-01-31T00:00:00Z","secret":"https://example.invalid/link","secret_url":"https://example.invalid/legacy"}`
	for _, tc := range []struct {
		verb, format string
		args         []string
	}{
		{"list", "table", []string{"--limit", "1"}},
		{"get", "table", []string{id}},
		{"create", "table", []string{"--backend", id, "--tenant", id, "--user", id}},
		{"update", "table", []string{id, "--description=backup"}},
		{"get", "yaml", []string{id}},
		{"list", "json", []string{"--limit", "1"}},
	} {
		t.Run(tc.verb+" "+tc.format, func(t *testing.T) {
			isolate(t)
			body := fixture
			if tc.verb == "list" {
				body = "[" + body + "]"
			}
			if tc.verb == "update" {
				body = strings.Replace(body, `,"name":"alice"`, "", 1)
			}
			srv, _ := server(t, 200, body)
			args := append([]string{"--api-base-url", srv.URL, "--token", "test-token", "-o", tc.format, "storage", "key", tc.verb}, tc.args...)
			out, _, err := run(t, args...)
			require.NoError(t, err)
			if tc.format == "table" {
				require.Contains(t, out, "****************VFD6")
				require.Contains(t, out, "backup")
				require.Contains(t, out, "2027-01-31T00:00:00Z")
				require.Contains(t, out, id)
				if tc.verb == "update" {
					require.Contains(t, out, "user-id")
				} else {
					require.Contains(t, out, "alice")
				}
			}
			if tc.verb == "create" {
				require.Contains(t, out, "https://example.invalid/link")
			} else {
				require.NotContains(t, out, "example.invalid")
			}
		})
	}
}
