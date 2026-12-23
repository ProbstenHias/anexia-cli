package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrontierCreate(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		noun, path, body string
		flags            []string
	}{
		{"api", "api.json", `{"name":"demo","transfer_protocol":"http"}`, []string{"--name", "demo"}},
		{"endpoint", "endpoint.json", `{"name":"demo","api_identifier":"` + id + `","path":"/demo"}`, []string{"--name", "demo", "--api", id, "--path", "/demo"}},
		{"action", "action.json", `{"endpoint_identifier":"` + id + `","http_request_method":"GET","type":"url_rewrite","meta":{"url_rewrite_url":"https://example.com"}}`, []string{"--endpoint", id, "--method", "GET", "--type", "rewrite", "--rewrite-url", "https://example.com"}},
		{"deployment", "api.json/" + id + "/deploy", `{"slug":"demo"}`, []string{"--api", id, "--slug", "demo", "--yes"}},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			srv, last := server(t, 200, `{"identifier":"`+id+`","deployment_identifier":"`+id+`","name":"demo"}`)
			_, _, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "token", "frontier", tt.noun, "create"}, tt.flags...)...)
			require.NoError(t, err)
			require.Equal(t, "POST", last.method)
			require.Equal(t, "/api/frontier/v1/"+tt.path, last.path)
			require.Empty(t, last.query)
			require.JSONEq(t, tt.body, last.body)
		})
	}
}

func TestFrontierResourceVerbs(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const parent = "123456789abcdef0123456789abcdef0"
	for _, tt := range []struct{ noun, scope, item, changeFlag, changeValue, wantUpdate string }{
		{"api", "", `{"identifier":"` + id + `","name":"demo","transfer_protocol":"http"}`, "description", "", `{"identifier":"` + id + `","name":"demo","transfer_protocol":"http","description":""}`},
		{"endpoint", "api", `{"identifier":"` + id + `","api_identifier":"` + parent + `","name":"demo","path":"/demo"}`, "path", "/new", `{"identifier":"` + id + `","api_identifier":"` + parent + `","name":"demo","path":"/new"}`},
		{"action", "endpoint", `{"identifier":"` + id + `","endpoint_identifier":"` + parent + `","http_request_method":"GET","type":"url_rewrite","meta":{"url_rewrite_url":"https://example.com"}}`, "method", "put", `{"identifier":"` + id + `","endpoint_identifier":"` + parent + `","http_request_method":"PUT","type":"url_rewrite","meta":{"url_rewrite_url":"https://example.com"}}`},
		{"deployment", "", `{"identifier":"` + id + `","name":"demo","slug":"demo","state":"disabled"}`, "", "", ""},
	} {
		for _, verb := range []string{"list", "get", "delete", "update"} {
			if verb == "update" && tt.changeFlag == "" {
				continue
			}
			t.Run(tt.noun+"/"+verb, func(t *testing.T) {
				method, path, response := "GET", "/api/frontier/v1/"+tt.noun+".json", tt.item
				args := []string{"api-gateway", tt.noun, verb}
				if tt.scope != "" {
					args = append(args, "--"+tt.scope, parent)
				}
				if verb == "list" {
					args = append(args, "--limit", "1")
					response = `{"data":{"data":[` + tt.item + `]}}`
				} else {
					args = append(args, id)
					path += "/" + id
				}
				if verb == "delete" {
					method = "DELETE"
					args = append(args, "--yes")
				}
				if verb == "update" {
					method = "PUT"
					args = append(args, "--"+tt.changeFlag, tt.changeValue)
				}
				srv, last := server(t, 200, response)
				_, _, err := run(t, append([]string{"--api-base-url", srv.URL, "--token", "token"}, args...)...)
				require.NoError(t, err)
				require.Equal(t, method, last.method)
				require.Equal(t, path, last.path)
				if verb == "list" {
					require.Contains(t, last.query, "page=1")
				} else {
					require.Empty(t, last.query)
				}
				if verb == "update" {
					require.JSONEq(t, tt.wantUpdate, last.body)
				} else {
					require.Empty(t, last.body)
				}
			})
		}
	}
}

func TestFrontierRejectsWrongActionFlags(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct{ kind, flag string }{{"rewrite", "mock-body"}, {"mock", "function"}, {"function", "rewrite-url"}, {"async-result", "mock-language"}} {
		t.Run(tt.kind, func(t *testing.T) {
			srv, last := server(t, 200, `{}`)
			_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "api-gateway", "action", "create", "--endpoint", id, "--type", tt.kind, "--method", "GET", "--"+tt.flag, "value")
			require.ErrorContains(t, err, "action flags must match")
			require.Empty(t, last.method)
		})
	}
}

func TestFrontierEndpointResolvesNamesWithinAPI(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const parent = "123456789abcdef0123456789abcdef0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		assert.Equal(t, http.MethodGet, r.Method)
		switch r.URL.Path {
		case "/api/frontier/v1/api.json":
			if r.URL.Query().Get("page") == "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"`+parent+`","name":"My API"}]}}`)
				return
			}
		case "/api/frontier/v1/endpoint.json":
			if r.URL.Query().Get("page") == "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"wrong","name":"Status","api_identifier":"other"},{"identifier":"`+id+`","name":"Status","api_identifier":"`+parent+`"}]}}`)
				return
			}
		case "/api/frontier/v1/endpoint.json/" + id:
			_, _ = io.WriteString(w, `{"identifier":"`+id+`","name":"Status","api_identifier":"`+parent+`"}`)
			return
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		assert.Equal(t, "2", r.URL.Query().Get("page"))
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "api-gateway", "endpoint", "get", "status", "--api", "my api")
	require.NoError(t, err)
	require.Contains(t, out, id)
}

func TestFrontierDeployConfirmsOnlyReplacement(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name, active string
		wantPost     bool
	}{{"first deployment", "", true}, {"replacement", "existing-deployment", false}} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, 200, `{"identifier":"`+id+`","name":"demo","deployment_identifier":"`+tt.active+`"}`)
			_, notices, err := run(t, "--api-base-url", srv.URL, "--token", "token", "frontier", "deployment", "create", "--api", id)
			if tt.wantPost {
				require.NoError(t, err)
				require.Equal(t, "POST", last.method)
				require.Contains(t, notices, "started deployment")
				return
			}
			require.ErrorContains(t, err, "pass --yes")
			require.Equal(t, "GET", last.method)
			require.Contains(t, notices, "Replace the live deployment")
		})
	}
}

func TestFrontierFunctionActionLooksUpFunctionName(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	const endpoint = "123456789abcdef0123456789abcdef0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/e5e/v1/function.json":
			assert.Equal(t, http.MethodGet, r.Method)
			if r.URL.Query().Get("page") == "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"`+id+`","name":"Worker"}]}}`)
				return
			}
			assert.Equal(t, "2", r.URL.Query().Get("page"))
			_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
		case "/api/frontier/v1/action.json":
			assert.Equal(t, http.MethodPost, r.Method)
			data, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.JSONEq(t, `{"endpoint_identifier":"`+endpoint+`","http_request_method":"POST","type":"e5e_async_function","meta":{"e5e_async_function_function":"`+id+`"}}`, string(data))
			_, _ = io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "--api-base-url", srv.URL, "--token", "token", "frontier", "action", "create", "--endpoint", endpoint, "--method", "post", "--type", "async-function", "--function", "worker")
	require.NoError(t, err)
}
