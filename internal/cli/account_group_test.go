package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountGroupReadAndCreate(t *testing.T) {
	const group = "0123456789abcdef0123456789abcdef"
	const permission = "11111111111111111111111111111111"
	for _, tt := range []struct {
		name, method, path, body, want string
		args                           []string
	}{
		{"list groups", http.MethodGet, "/api/core/v1/permissiongroup.json", `{"data":[{"name":"Ops"}]}`, "Ops", []string{"list", "--limit", "1"}},
		{"get group", http.MethodGet, "/api/core/v1/permissiongroup.json/" + group, `{"name":"Ops"}`, "Ops", []string{"get", group}},
		{"create with a permission ID", http.MethodPost, "/api/core/v1/permissiongroup.json", `{"identifier":"` + group + `"}`, group, []string{"create", "--name", "Ops", "--permission", permission}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, tt.body)
			args := append([]string{"permission-group", "--token", "tok", "--api-base-url", srv.URL}, tt.args...)
			stdout, _, err := run(t, args...)
			require.NoError(t, err)
			require.Contains(t, stdout, tt.want)
			require.Equal(t, tt.method, last.method)
			require.Equal(t, tt.path, last.path)
			if tt.method == http.MethodPost {
				require.JSONEq(t, `{"name":"Ops","comment":"","permissions":[{"identifier":"`+permission+`","name":""}],"visible":true}`, last.body)
			}
		})
	}
}

func TestAccountPermissionListPlainArray(t *testing.T) {
	isolate(t)
	const path = "/api/core/v1/permissiongroup/permissions.json"
	permissions := make([]map[string]string, 203)
	for i := range permissions {
		permissions[i] = map[string]string{"name": fmt.Sprintf("permission-%d", i), "identifier": fmt.Sprintf("%032x", i)}
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(permissions))
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "permission-group", "permission", "list", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	var got []map[string]string
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.Equal(t, permissions, got)
}

func TestAccountGroupDeleteConfirmsIdentity(t *testing.T) {
	const group = "0123456789abcdef0123456789abcdef"
	for _, answer := range []string{"n\n", "y\n"} {
		t.Run(answer[:1], func(t *testing.T) {
			isolate(t)
			var methods []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				require.Equal(t, "/api/core/v1/permissiongroup.json/"+group, r.URL.Path)
				if r.Method == http.MethodDelete {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"name":"Ops","identifier":"` + group + `"}`))
			}))
			t.Cleanup(srv.Close)
			_, notices, err := runWithInput(t, answer, "permission-group", "delete", group, "--token", "tok", "--api-base-url", srv.URL)
			require.Contains(t, notices, `Delete permission group "Ops" (`+group+`)`)
			if answer == "y\n" {
				require.NoError(t, err)
				require.Equal(t, []string{http.MethodGet, http.MethodDelete}, methods)
			} else {
				require.Error(t, err)
				require.Equal(t, []string{http.MethodGet}, methods)
			}
		})
	}
}

func TestAccountGroupPermissionsUpdate(t *testing.T) {
	const group = "0123456789abcdef0123456789abcdef"
	const read = "11111111111111111111111111111111"
	const write = "22222222222222222222222222222222"
	const other = "33333333333333333333333333333333"
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"keep existing permissions", []string{"--add-permission", write, "--visible=false"}, `{"permissions":["` + read + `","` + other + `","` + write + `"],"visible":false}`},
		{"remove by name", []string{"--remove-permission", "Read"}, `{"permissions":["` + other + `"]}`},
		{"reject unassigned ID", []string{"--remove-permission", write}, ""},
		{"reject missing name", []string{"--remove-permission", "Missing"}, ""},
		{"refuse removing all", []string{"--remove-permission", read, "--remove-permission", other}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			var updated bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/core/v1/permissiongroup.json/" + group:
					_, _ = w.Write([]byte(`{"identifier":"` + group + `","name":"Ops","permissions":[{"identifier":"` + read + `","name":"Read"},{"identifier":"` + other + `","name":"Other"}]}`))
				case "PUT /api/core/v1/permissiongroup.json/" + group:
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					require.JSONEq(t, tt.want, string(body))
					updated = true
					_, _ = w.Write([]byte(`{}`))
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)
			args := append([]string{"permission-group", "update", group, "--token", "tok", "--api-base-url", srv.URL}, tt.args...)
			_, _, err := run(t, args...)
			if tt.want == "" {
				require.Error(t, err)
				if tt.name == "refuse removing all" {
					require.ErrorContains(t, err, "SDK omits an empty permissions list")
				}
				require.False(t, updated)
				return
			}
			require.NoError(t, err)
			require.True(t, updated)
		})
	}
}

func TestAccountGroupUpdateReadbackFailure(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "permission-group", "update", id, "--name", "Ops", "--token", "tok", "--api-base-url", srv.URL)
	require.ErrorContains(t, err, "update succeeded but reading back the permission group failed")
	require.Equal(t, []string{http.MethodPut, http.MethodGet}, methods)
}
