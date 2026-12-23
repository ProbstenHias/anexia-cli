package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestStorageBucketOperations(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const base = "/api/object_storage/v2/"
	const bucket = base + "bucket"
	const object = `{"identifier":"` + id + `","name":"example","object_count":"7","object_size":2048}`
	for _, tc := range []struct {
		name                               string
		args                               []string
		method, path, body, output, notice string
	}{
		{"list", []string{"list", "--limit", "1"}, "GET", bucket, "", "example", ""},
		{"get by name", []string{"get", "EXAMPLE"}, "GET", bucket + "/" + id, "", "2 KiB", ""},
		{"get raw values", []string{"get", id, "-o", "json"}, "GET", bucket + "/" + id, "", `"object_count": "7"`, ""},
		{"create by name", []string{"create", "--name", "example", "--region", "Vienna", "--backend", id, "--tenant", "Team", "--description=", "--versioning=false", "--object-lock-lifetime=24h", "--yes"}, "POST", bucket, `{"name":"example","region":"r1","backend":"` + id + `","tenant":"t1","description":"","versioning_active":false,"object_lock_lifetime":1}`, "example-suffix", "example-suffix"},
		{"decline permanent object lock", []string{"create", "--name", "example", "--region", "Vienna", "--backend", id, "--tenant", "Team", "--object-lock-lifetime=24h"}, "", "", "", "", "cannot be disabled later"},
		{"patch zero lock lifetime", []string{"update", id, "--description=", "--versioning=false", "--object-lock-lifetime", "0s"}, "PATCH", bucket + "/" + id, `{"description":"","versioning_active":false,"object_lock_lifetime":0}`, "example", ""},
		{"patch whole day", []string{"update", id, "--object-lock-lifetime", "24h"}, "PATCH", bucket + "/" + id, `{"object_lock_lifetime":1}`, "example", ""},

		{"delete", []string{"delete", id, "--yes"}, "DELETE", bucket + "/" + id, "", "", "deleted bucket"},
		{"delete contents", []string{"delete", id, "--with-contents", "--yes"}, "POST", bucket + "/" + id + "/trigger/empty_and_delete", `{"empty_and_delete":true}`, "", "started deletion of bucket"},
		{"decline delete contents", []string{"delete", id, "--with-contents"}, "", "", "", "", "all objects are lost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == tc.method && r.URL.Path == tc.path:
					calls++
					body, err := io.ReadAll(r.Body)
					if !assert.NoError(t, err) {
						return
					}
					if tc.body == "" {
						assert.Empty(t, body)
					} else {
						assert.JSONEq(t, tc.body, string(body))
					}
					if r.Method == "GET" {
						assert.Contains(t, r.URL.Query().Get("attributes"), "object_count")
					}
					if r.Method == "GET" && r.URL.Path == bucket {
						assert.Equal(t, "1", r.URL.Query().Get("page"))
						_, _ = io.WriteString(w, "["+object+"]")
						return
					}
					if tc.name == "create by name" {
						_, _ = io.WriteString(w, `{"name":"example-suffix"}`)
						return
					}
					_, _ = io.WriteString(w, object)
				case r.Method == "GET" && r.URL.Path == bucket+"/"+id:
					_, _ = io.WriteString(w, object)
				case r.Method == "GET" && (r.URL.Path == bucket || r.URL.Path == base+"region" || r.URL.Path == base+"tenant"):
					if r.URL.Query().Get("page") != "1" {
						_, _ = io.WriteString(w, `[]`)
						return
					}
					data := map[string]string{bucket: object, base + "region": `{"name":"Vienna","identifier":"r1"}`, base + "tenant": `{"name":"Team","identifier":"t1"}`}
					_, _ = io.WriteString(w, "["+data[r.URL.Path]+"]")
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			args := append([]string{"--api-base-url", srv.URL, "--token", "test-token", "storage", "bucket"}, tc.args...)
			out, notice, err := runWithInput(t, "n\n", args...)
			if tc.method == "" {
				require.Equal(t, errmap.ExitCanceled, errmap.ExitCode(err))
				require.Zero(t, calls)
			} else {
				require.NoError(t, err)
				require.Equal(t, 1, calls)
			}
			require.Contains(t, out, tc.output)
			require.Contains(t, notice, tc.notice)
		})
	}
}
