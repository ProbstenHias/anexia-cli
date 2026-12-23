package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerlessCommands(t *testing.T) {
	isolate(t)
	srv, last := server(t, 201, `{"identifier":"demo-id","name":"demo"}`)
	_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "e5e", "app", "create", "--name", "demo")
	require.NoError(t, err)
	require.Equal(t, "POST", last.method)
	require.Equal(t, "/api/e5e/v1/application.json", last.path)
	require.JSONEq(t, `{"name":"demo"}`, last.body)
}

func TestFunctionAppVerbs(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const path = "/api/e5e/v1/application.json"
	for _, tt := range []struct {
		name, method, path, response, body string
		args                               []string
	}{
		{"list", "GET", path, `{"data":{"data":[{"name":"demo"}]}}`, "", []string{"list", "--limit", "1"}},
		{"get", "GET", path + "/" + id, `{"name":"demo"}`, "", []string{"get", id}},
		{"update", "PUT", path + "/" + id, `{"name":"new"}`, `{"name":"new","identifier":"` + id + `"}`, []string{"update", id, "--name", "new"}},
		{"delete", "DELETE", path + "/" + id, `{"name":"demo"}`, "", []string{"delete", id, "--yes"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, tt.response)
			_, _, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "token", "function", "app"}, tt.args...)...)
			require.NoError(t, err)
			require.Equal(t, tt.method, last.method)
			require.Equal(t, tt.path, last.path)
			if tt.name == "list" {
				require.Contains(t, last.query, "page=1")
			} else {
				require.Empty(t, last.query)
			}
			if tt.body != "" {
				require.JSONEq(t, tt.body, last.body)
			} else {
				require.Empty(t, last.body)
			}
		})
	}
}

func TestFunctionReadsRedactSecrets(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const object = `{"identifier":"` + id + `","name":"demo","storage_backend_meta":{"git_password":"fixture-password","s3_access_key":"fixture-access-key"},"environment_variables":[{"name":"SECRET","value":"fixture-value","secret":true},{"name":"PUBLIC","value":"visible"}]}`
	for _, tt := range []struct {
		verb, format, body string
		args               []string
	}{
		{"list", "json", `{"data":{"data":[` + object + `]}}`, []string{"--limit", "1"}},
		{"get", "yaml", object, []string{id}},
		{"get", "table", object, []string{id}},
		{"delete", "tsv", object, []string{id, "--yes"}},
	} {
		t.Run(tt.verb+"/"+tt.format, func(t *testing.T) {
			srv, last := server(t, 200, tt.body)
			out, notices, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "token", "-o", tt.format, "function", tt.verb}, tt.args...)...)
			require.NoError(t, err)
			require.NotContains(t, out+notices, "fixture-")
			require.Contains(t, out+notices, "demo")
			if tt.verb == "delete" {
				require.Equal(t, "DELETE", last.method)
			}
		})
	}
}

func TestFunctionWrites(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const base = "/api/e5e/v1/function.json"
	for _, tt := range []struct {
		name           string
		args           []string
		response, body string
		wantErr        bool
	}{
		{"create with credentials", []string{"create", "--name", "demo", "--app", id, "--runtime", "python", "--entrypoint", "main", "--git-url", "https://example.com/repo", "--git-password-file", "-"}, `{"name":"demo","storage_backend_meta":{"git_password":"fixture-secret"}}`, `{"name":"demo","application_identifier":"` + id + `","runtime":"python","entrypoint":"main","storage_backend":"git","storage_backend_meta":{"git_url":"https://example.com/repo","git_password":"fixture-secret"}}`, false},
		{"reject multiple sources", []string{"create", "--name", "demo", "--app", id, "--runtime", "python", "--entrypoint", "main", "--git-url", "https://example.com/repo", "--archive", "-"}, `{}`, "", true},
		{"preserve env and hostnames", []string{"update", id, "--env", "NEW=value"}, `{"name":"demo","environment_variables":[{"name":"OLD","value":"keep","secret":false}],"hostnames":[{"hostname":"old","ip":"192.0.2.1"}]}`, `{"identifier":"` + id + `","name":"demo","environment_variables":[{"name":"NEW","value":"value","secret":false},{"name":"OLD","value":"keep","secret":false}],"hostnames":[{"hostname":"old","ip":"192.0.2.1"}]}`, false},
		{"refuse to overwrite unknown secret", []string{"update", id, "--name", "new"}, `{"environment_variables":[{"name":"EXISTING","secret":true}]}`, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, tt.response)
			out, notices, err := runWithInput(t, "fixture-secret", append([]string{"--api-base-url", srv.URL, "--token", "token", "-o", "json", "function"}, tt.args...)...)
			if tt.wantErr {
				require.Error(t, err)
				require.NotContains(t, []string{"PUT", "POST"}, last.method)
				return
			}
			require.NoError(t, err)
			require.NotContains(t, out+notices, "fixture-secret")
			if tt.args[0] == "create" {
				require.Equal(t, "POST", last.method)
				require.Equal(t, base, last.path)
			} else {
				require.Equal(t, "PUT", last.method)
				require.Equal(t, base+"/"+id, last.path)
			}
			require.JSONEq(t, tt.body, last.body)
		})
	}
}

func TestFunctionCreateArchiveResolvesAppName(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const appPath = "/api/e5e/v1/application.json"
	const functionPath = "/api/e5e/v1/function.json"
	archive := filepath.Join(t.TempDir(), "source.zip")
	require.NoError(t, os.WriteFile(archive, []byte("PK\x03\x04"), 0o600))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == appPath && r.Method == http.MethodGet:
			switch r.URL.Query().Get("page") {
			case "1":
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"`+id+`","name":"Demo App"}]}}`)
			case "2":
				_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
			default:
				t.Errorf("unexpected app list query %s", r.URL.RawQuery)
				w.WriteHeader(http.StatusBadRequest)
			}
		case r.URL.Path == functionPath && r.Method == http.MethodPost:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.URL.RawQuery != "" {
				t.Errorf("unexpected create query %s", r.URL.RawQuery)
			}
			if !assert.JSONEq(t, `{"name":"demo","runtime":"python","entrypoint":"main","application_identifier":"`+id+`","storage_backend":"archive","storage_backend_meta":{"archive_file":{"name":"source.zip","content":"data:application/zip;base64,UEsDBA=="}}}`, string(data)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{"name":"demo"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "function", "create", "--name", "demo", "--runtime", "python", "--entrypoint", "main", "--app", "demo app", "--archive", archive)
	require.NoError(t, err)
	require.Contains(t, out, "demo")
}
