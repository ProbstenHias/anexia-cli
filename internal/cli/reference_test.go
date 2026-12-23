package cli_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestReferenceUsage(t *testing.T) {
	isolate(t)
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"vlan", "list", "--location="}, "--location"},
		{[]string{"vlan", "list", "--status="}, "--status"},
		{[]string{"vlan", "get"}, "accepts 1 arg"},
		{[]string{"vlan", "get", "--bad"}, "unknown flag"},
		{[]string{"vm", "lsit"}, "Did you mean: list"},
		{[]string{"vm", "template", "lsit"}, "Did you mean: list"},
		{[]string{"locaiton"}, "Did you mean: location"},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			_, _, err := run(t, tt.args...)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, tt.want)
			require.Equal(t, 1, strings.Count(err.Error(), "invalid usage:"))
		})
	}
}

func TestReferenceLocationGet(t *testing.T) {
	for _, input := range []string{"ANX04", "vienna", "core-id", "ANX05"} {
		t.Run(input, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				first := r.URL.Query().Get("page") == "1"
				switch r.URL.EscapedPath() {
				case "/api/core/v1/location.json":
					items := `[]`
					if first {
						items = `[{"identifier":"core-id","code":"ANX04","name":"Vienna","city_code":"VIE"},{"identifier":"other-id","code":"ANX05","name":"Graz"}]`
					}
					_, _ = fmt.Fprintf(w, `{"data":{"data":%s}}`, items)
				case "/api/vsphere/v1/provisioning/location.json":
					items := `[]`
					if first {
						items = `[{"id":"vsphere id","code":"ANX04"}]`
					}
					_, _ = fmt.Fprintf(w, `{"data":%s}`, items)
				case "/api/vsphere/v1/provisioning/location.json/vsphere%20id/availability_zone":
					_, _ = io.WriteString(w, `[{"identifier":"az-1","name":"zone one"}]`)
				case "/api/vsphere/v1/provisioning/disk_type.json/vsphere%20id":
					_, _ = io.WriteString(w, `[{"id":"disk-1","storage_type":"SSD"}]`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, _, err := run(t, "location", "get", input, "-o", "json", "--api-base-url", srv.URL, "--token", "test-token")
			require.NoError(t, err)
			if input == "ANX05" {
				require.Contains(t, out, `"identifier": "other-id"`)
				require.NotContains(t, out, `"availability_zones"`)
				return
			}
			require.Contains(t, out, `"city_code": "VIE"`)
			require.Contains(t, out, `"availability_zones"`)
			require.Contains(t, out, `"disk_types"`)
			require.Contains(t, out, `"storage_type": "SSD"`)
		})
	}
}

func TestLocationGetWithoutVSphereAccess(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/core/v1/location.json" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		items := `[]`
		if r.URL.Query().Get("page") == "1" {
			items = `[{"identifier":"core-id","code":"ANX04","name":"Vienna"}]`
		}
		_, _ = fmt.Fprintf(w, `{"data":{"data":%s}}`, items)
	}))
	defer srv.Close()
	out, stderr, err := run(t, "location", "get", "ANX04", "--api-base-url", srv.URL, "--token", "test-token")
	require.NoError(t, err)
	require.Contains(t, out, "core-id")
	require.Contains(t, stderr, "warning: could not read the vSphere data")
}

func TestReferenceVLANPatch(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.EscapedPath() {
		case "GET /api/vlan/v1/vlan.json":
			data := `[]`
			if r.URL.Query().Get("page") == "1" {
				data = `[{"identifier":"a b","name":"office"}]`
			}
			_, _ = fmt.Fprintf(w, `{"data":{"data":%s}}`, data)
		case "PUT /api/vlan/v1/vlan.json/a%20b":
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("update body = %s, error = %v", data, err)
			}
			assert.JSONEq(t, `{"vm_provisioning":false,"description_customer":""}`, string(data))
			_, _ = io.WriteString(w, `{"identifier":"a b","name":"office","description_customer":""}`)
		default:
			t.Errorf("unexpected endpoint %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	out, _, err := run(t, "vlan", "update", "OFFICE", "--description", "", "--vm-provisioning=false", "-o", "json", "--api-base-url", srv.URL, "--token", "test-token")
	require.NoError(t, err)
	require.JSONEq(t, `{"identifier":"a b","name":"office","description_customer":""}`, out)
}

func TestReferenceVLANVerbs(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name               string
		input              string
		args               []string
		method, path, body string
	}{
		{"get by ID", "", []string{"get", id}, "GET", "/api/vlan/v1/vlan.json/" + id, ""},
		{"filter by code", "", []string{"list", "--location", "anx04", "--status", "Active", "--limit", "1"}, "GET", "/api/vlan/v1/vlan/filtered.json", ""},
		{"create at named location", "", []string{"create", "--location", "vienna", "--description", "office"}, "POST", "/api/vlan/v1/vlan.json", `{"location":"core-id","description_customer":"office","vm_provisioning":false}`},
		{"delete", "yes\n", []string{"delete", id}, "DELETE", "/api/vlan/v1/vlan.json/" + id, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			seen := make(chan struct{}, 1)
			object := `{"identifier":"` + id + `","name":"VLAN 2000","description_customer":"office"}`
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/api/core/v1/location.json":
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"core-id","name":"Vienna","code":"ANX04"}]}}`)
					} else {
						_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
					}
				case r.Method == tt.method && r.URL.Path == tt.path:
					select {
					case seen <- struct{}{}:
					default:
						t.Error("duplicate operation")
					}
					if tt.body != "" {
						data, err := io.ReadAll(r.Body)
						assert.NoError(t, err)
						assert.JSONEq(t, tt.body, string(data))
					}
					if r.URL.Path == "/api/vlan/v1/vlan/filtered.json" {
						assert.Equal(t, "core-id", r.URL.Query().Get("location"))
						assert.Equal(t, "Active", r.URL.Query().Get("status"))
						_, _ = fmt.Fprintf(w, `{"data":{"data":[%s]}}`, object)
					} else if r.Method != "DELETE" {
						_, _ = io.WriteString(w, object)
					}
				case tt.method == "DELETE" && r.Method == "GET" && r.URL.Path == tt.path:
					_, _ = io.WriteString(w, object)
				default:
					t.Errorf("unexpected endpoint %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, notices, err := runWithInput(t, tt.input, append([]string{"vlan", "--token", "test-token", "--api-base-url", srv.URL, "-o", "json"}, tt.args...)...)
			require.NoError(t, err)
			require.Len(t, seen, 1)
			if tt.method == "DELETE" {
				require.Empty(t, out)
				require.Contains(t, notices, `deleted VLAN "VLAN 2000" (`+id+`)`)
			} else {
				require.Contains(t, out, `"description_customer": "office"`)
			}
		})
	}
}
