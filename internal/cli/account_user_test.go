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
	for _, tt := range []struct{ verb, kind, access, enabled string }{
		{"get", "user", `{"basic":true,"token":false,"signature":true}`, `{"basic":true,"token":false,"signature":true}`},
		{"delete", "user", `{"basic":true,"token":false,"signature":true}`, ""},
		{"get", "service_user", `{"token":"a-secret","signature":"another-secret"}`, `{"basic":false,"token":true,"signature":true}`},
	} {
		t.Run(tt.verb+" "+tt.kind, func(t *testing.T) {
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
					_, _ = w.Write([]byte(`{"identifier":"user-1","email":"ana@example.com","first_name":"Ana","last_name":"Example","mobile":"123","type":"` + tt.kind + `","api_access":` + tt.access + `}`))
				case "DELETE /api/core/v1/user.json/user-1":
					deleted = true
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)
			out, notices, err := runWithInput(t, "y\n", "user", tt.verb, "ANA@example.com", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
			require.NoError(t, err)
			require.Equal(t, tt.verb == "delete", deleted)
			require.NotContains(t, out+notices, "secret")
			if deleted {
				require.Contains(t, notices, `Delete user "Ana Example" (user-1)`)
			} else {
				require.Contains(t, out, "ana@example.com")
				var item struct {
					Mobile string          `json:"mobile"`
					Access json.RawMessage `json:"api_access"`
				}
				require.NoError(t, json.Unmarshal([]byte(out), &item))
				require.Equal(t, "123", item.Mobile)
				require.JSONEq(t, tt.enabled, string(item.Access))
			}
		})
	}
}
