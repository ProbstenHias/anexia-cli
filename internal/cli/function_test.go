package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServerlessCommands(t *testing.T) {
	isolate(t)
	for _, tt := range []struct{ group, noun, path, body string }{
		{"e5e", "app", "/api/e5e/v1/application.json", `{"name":"demo"}`},
	} {
		t.Run(tt.group, func(t *testing.T) {
			srv, last := server(t, 201, `{"identifier":"demo-id","name":"demo"}`)
			_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", tt.group, tt.noun, "create", "--name", "demo")
			require.NoError(t, err)
			require.Equal(t, "POST", last.method)
			require.Equal(t, tt.path, last.path)
			require.JSONEq(t, tt.body, last.body)
		})
	}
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
