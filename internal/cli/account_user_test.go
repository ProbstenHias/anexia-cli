package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountUserSearch(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{"data":[{"identifier":"user-1","email":"ana@example.com"}]}`)
	stdout, _, err := run(t, "user", "list", "--search", "ana+test", "--limit", "1", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stdout, "ana@example.com")
	require.Equal(t, http.MethodGet, last.method)
	require.Equal(t, "/api/core/v1/user/search.json", last.path)
	require.Contains(t, last.query, "query=ana%2Btest")
}

func TestAccountUserCreateAndResolveGroup(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/core/v1/permissiongroup.json":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"data":[{"identifier":"g-1","name":"Ops"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "POST /api/core/v1/user.json":
			var body struct {
				Groups       []string `json:"permission_groups"`
				Email        string   `json:"email"`
				SendPassword bool     `json:"send_password"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, []string{"g-1"}, body.Groups)
			require.Equal(t, "ana@example.com", body.Email)
			require.True(t, body.SendPassword)
			_, _ = w.Write([]byte(`{"identifier":"user-1"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	stdout, _, err := run(t, "user", "create", "--email", "ana@example.com", "--last-name", "Example", "--permission-group", "ops", "--send-password", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stdout, "user-1")
}

func TestAccountUserGetAndDeleteByEmail(t *testing.T) {
	for _, verb := range []string{"get", "delete"} {
		t.Run(verb, func(t *testing.T) {
			isolate(t)
			var deleted bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/core/v1/user.json":
					if r.URL.Query().Get("page") == "1" {
						_, _ = w.Write([]byte(`{"data":[{"identifier":"user-1","email":"ana@example.com"}]}`))
						return
					}
					_, _ = w.Write([]byte(`{"data":[]}`))
				case "GET /api/core/v1/user.json/user-1":
					_, _ = w.Write([]byte(`{"identifier":"user-1","email":"ana@example.com","first_name":"Ana","last_name":"Example","api_access":{"token":"a-secret","signature":"another-secret"}}`))
				case "DELETE /api/core/v1/user.json/user-1":
					deleted = true
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)
			out, notices, err := runWithInput(t, "y\n", "user", verb, "ANA@example.com", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
			require.NoError(t, err)
			require.Equal(t, verb == "delete", deleted)
			if deleted {
				require.Contains(t, notices, `Delete user "Ana Example" (user-1)`)
			} else {
				require.Contains(t, out, "ana@example.com")
				require.NotContains(t, out, "secret")
			}
		})
	}
}
