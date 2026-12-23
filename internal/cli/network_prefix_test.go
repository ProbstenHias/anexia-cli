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

func TestPrefixLookupUsesCIDRAsSearch(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ipam/v1/prefix.json":
			if r.URL.Query().Get("page") == "1" && r.URL.Query().Get("search") == "10.0.0.0/24" {
				_, _ = w.Write([]byte(twoPrefixes))
				return
			}
			_, _ = w.Write([]byte(noPrefixes))
		case "/api/ipam/v1/prefix.json/p-1":
			_, _ = w.Write([]byte(`{"identifier":"p-1","name":"10.0.0.0/24"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	out, _, err := run(t, "prefix", "get", "10.0.0.0/24", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, out, "p-1")
}

func TestPrefixCreateSize(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv, last := server(t, http.StatusOK, `{"identifier":"`+id+`"}`)
	_, _, err := run(t, "prefix", "create", "--location", id, "--size", "/29", "--ip-version", "4", "--type", "public", "--new-vlan", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, last.method)
	require.JSONEq(t, `{"location":"`+id+`","version":4,"type":0,"netmask":29,"new_vlan":true,"create_empty":false}`, last.body)
}

func TestPrefixIDOperations(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const path = "/api/ipam/v1/prefix.json/" + id
	const object = `{"identifier":"` + id + `","name":"10.0.0.0/24","status":"Active"}`
	for _, tt := range []struct {
		name, input  string
		args         []string
		method, body string
		code         int
	}{
		{name: "update just description", args: []string{"update", id, "--description", "office"}, method: http.MethodPut, body: `{"description_customer":"office"}`},
		{name: "start deletion", input: "yes\n", args: []string{"delete", id}, method: http.MethodDelete},
		{name: "delete not found", input: "yes\n", args: []string{"delete", id}, method: http.MethodDelete, code: errmap.ExitNotFound},
		{name: "decline delete", input: "no\n", args: []string{"delete", id}, method: http.MethodGet, code: errmap.ExitCanceled},
		{name: "wait for active", args: []string{"create", "--location", id, "--size", "29", "--ip-version", "4", "--type", "private", "--new-vlan", "--wait"}, method: http.MethodGet},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			seen := make(chan string, 3)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				seen <- r.Method
				switch r.Method {
				case http.MethodPost:
					assert.Equal(t, "/api/ipam/v1/prefix.json", r.URL.Path)
					_, _ = io.WriteString(w, `{"identifier":"`+id+`","name":"newPrefixV4-144752/29"}`)
					return
				case http.MethodPut:
					data, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					assert.JSONEq(t, tt.body, string(data))
					assert.Equal(t, path, r.URL.Path)
				default:
					assert.Equal(t, path, r.URL.Path)
				}
				if r.Method == http.MethodDelete {
					if tt.code == errmap.ExitNotFound {
						w.WriteHeader(http.StatusNotFound)
					}
					return
				}
				_, _ = io.WriteString(w, object)
			}))
			defer srv.Close()
			args := append([]string{"prefix", "--token", "tok", "--api-base-url", srv.URL}, tt.args...)
			out, notices, err := runWithInput(t, tt.input, append(args, "-o", "json")...)
			require.Equal(t, tt.code, errmap.ExitCode(err), "%v", err)
			close(seen)
			var methods []string
			for m := range seen {
				methods = append(methods, m)
			}
			switch tt.args[0] {
			case "create":
				require.Contains(t, out, `"name": "10.0.0.0/24"`)
				require.Contains(t, out, `"status": "Active"`)
				require.Equal(t, []string{http.MethodPost, http.MethodGet}, methods)
			case "delete":
				require.Contains(t, notices, `"10.0.0.0/24" (`+id+`)`)
				if tt.method == http.MethodDelete {
					if tt.code == 0 {
						require.Contains(t, notices, "started deletion of prefix")
					}
					require.Equal(t, []string{http.MethodGet, http.MethodDelete}, methods)
					return
				}
				require.Equal(t, []string{http.MethodGet}, methods)
			default:
				require.Equal(t, []string{tt.method}, methods)
			}
		})
	}
}

func TestNetworkCreateWaitFailureReportsCreatedResource(t *testing.T) {
	for _, tt := range []struct {
		noun  string
		flags []string
	}{
		{"prefix", []string{"--location", addressID, "--size", "29", "--ip-version", "4", "--type", "public", "--new-vlan"}},
		{"address", []string{"--prefix", addressID, "--address", "10.0.0.4"}},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost {
					_, _ = io.WriteString(w, addressObject)
					return
				}
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/ipam/v1/"+tt.noun+".json/"+addressID, r.URL.Path)
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"error":{"code":403}}`)
			}))
			defer srv.Close()
			args := append([]string{tt.noun, "create", "--wait", "--token", "tok", "--api-base-url", srv.URL}, tt.flags...)
			_, _, err := run(t, args...)
			require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
			require.ErrorContains(t, err, tt.noun+" "+addressID+" was created")
			require.ErrorContains(t, err, "get "+addressID)
			require.NotContains(t, err.Error(), "creating "+tt.noun+":")
		})
	}
}
