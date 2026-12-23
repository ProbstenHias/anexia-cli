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

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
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

func TestFunctionUpdateSafety(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name, current, want string
		flags               []string
	}{
		{"secret downgrade", `{"environment_variables":[{"name":"TOKEN","secret":true}]}`, "--secret-env", []string{"--env", "TOKEN=value"}},
		{"fractional timeout", `{}`, "positive whole number of seconds", []string{"--execution-timeout", "1500ms"}},
		{"missing archive content", `{"storage_backend":"archive","storage_backend_meta":{"archive_file":{"name":"source.zip"}}}`, "--archive", []string{"--name", "demo"}},
		{"missing S3 credentials", `{"storage_backend":"s3","storage_backend_meta":{"s3_secret_key":"redacted"}}`, "--s3-secret-key-file", []string{"--s3-endpoint", "https://s3.example.com", "--s3-bucket", "bucket", "--s3-object", "source.zip"}},
		{"missing archive", `{"storage_backend":"archive"}`, "--archive", []string{"--name", "demo"}},
		{"missing git password", `{"storage_backend":"git","storage_backend_meta":{"git_password":"redacted"}}`, "--git-password-file", []string{"--git-url", "https://example.com/repo"}},
		{"secret used as filename", `{}`, "TOKEN", []string{"--secret-env", "TOKEN=fixture-do-not-print"}},
		{"secret empty filename", `{}`, "TOKEN", []string{"--secret-env", "TOKEN="}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, tt.current)
			out, notices, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "token", "function", "update", id}, tt.flags...)...)
			require.ErrorContains(t, err, tt.want)
			require.NotContains(t, out+notices+err.Error(), "fixture-do-not-print")
			require.NotContains(t, err.Error(), "--file")
			require.Equal(t, "GET", last.method)
		})
	}
}

func TestFunctionWriteUnitsAndSecretInput(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, last := server(t, 200, `{"storage_backend":"git","storage_backend_meta":{"git_branch":"main"}}`)
	_, _, err := runWithInput(t, "secret\r\n", "--api-base-url", srv.URL, "--token", "token", "function", "update", id, "--git-url", "https://example.com/repo", "--git-password-file", "-", "--memory", "512", "--cpu", "50", "--execution-timeout", "1m")
	require.NoError(t, err)
	require.Equal(t, "PUT", last.method)
	require.JSONEq(t, `{"identifier":"`+id+`","storage_backend":"git","storage_backend_meta":{"git_url":"https://example.com/repo","git_branch":"main","git_password":"secret"},"quota_memory":512,"quota_cpu":50,"quota_timeout":60}`, last.body)
}

func TestFunctionHTTPErrorDoesNotPrintBody(t *testing.T) {
	isolate(t)
	srv, _ := server(t, 422, `{"message":"fixture-do-not-print"}`)
	_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "function", "list")
	require.ErrorContains(t, err, "422")
	require.NotContains(t, err.Error(), "fixture-do-not-print")
}

func TestFunctionSecretFiles(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name, flag, input, field string
		wantErr                  bool
	}{
		{"secret environment value", "--secret-env", "value\r\n", `"environment_variables":[{"name":"TOKEN","value":"value","secret":true}]`, false},
		{"private key", "--git-private-key-file", "key\n", `"git_private_key":"key\n"`, false},
		{"empty secret", "--secret-env", "\r\n", "", true},
		{"empty credential", "--git-private-key-file", "\r\n", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, `{}`)
			args := []string{"--api-base-url", srv.URL, "--token", "token", "function", "update", id, tt.flag}
			if tt.flag == "--secret-env" {
				args = append(args, "TOKEN=-")
			} else {
				args = append(args, "-", "--git-url", "https://example.com/repo")
			}
			_, _, err := runWithInput(t, tt.input, args...)
			if tt.wantErr {
				require.ErrorContains(t, err, "must not be empty")
				require.Equal(t, "GET", last.method)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "PUT", last.method)
			require.Contains(t, last.body, tt.field)
		})
	}
}

func TestFunctionInputFailureCauses(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	missing := filepath.Join(t.TempDir(), "fixture-hidden")
	for _, tt := range []struct {
		name, want string
		flags      []string
	}{
		{"missing secret file", "no such file or directory", []string{"--secret-env", "TOKEN=" + missing}},
		{"missing credential file", "no such file or directory", []string{"--git-url", "https://example.com/repo", "--git-password-file", missing}},
		{"stdin used twice", "only one input can read from stdin", []string{"--git-url", "https://example.com/repo", "--git-password-file", "-", "--secret-env", "TOKEN=-"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, `{}`)
			_, _, err := runWithInput(t, "value", append([]string{"--api-base-url", srv.URL, "--token", "token", "function", "update", id}, tt.flags...)...)
			require.ErrorContains(t, err, tt.want)
			require.NotContains(t, err.Error(), missing)
			require.Equal(t, "GET", last.method)
		})
	}
}

func TestFunctionClearGitCredential(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, last := server(t, 200, `{"storage_backend":"git","storage_backend_meta":{"git_password":"old"}}`)
	_, _, err := runWithInput(t, "new-key\n", "--api-base-url", srv.URL, "--token", "token", "function", "update", id, "--git-url", "https://example.com/repo", "--git-password-file=", "--git-private-key-file=-")
	require.NoError(t, err)
	require.Equal(t, "PUT", last.method)
	require.JSONEq(t, `{"identifier":"`+id+`","storage_backend":"git","storage_backend_meta":{"git_url":"https://example.com/repo","git_password":"","git_private_key":"new-key\n"}}`, last.body)
}

func TestFunctionCreateRejectsEmptyCredentialFlag(t *testing.T) {
	isolate(t)
	srv, last := server(t, 200, `{}`)
	_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "function", "create", "--name", "f", "--app", "0123456789abcdef0123456789abcdef", "--runtime", "python", "--entrypoint", "main", "--git-url", "https://example.com/repo", "--git-password-file=")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
	require.ErrorContains(t, err, "--git-password-file")
	require.NotEqual(t, "POST", last.method)
}
