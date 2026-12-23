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

func TestAddressCombinedFilters(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{"data":{"data":[{"identifier":"a-1","name":"10.0.0.1"}]}}`)
	_, _, err := run(t, "address", "list", "--search", "10.0.", "--private=false", "--limit", "1", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "/api/ipam/v1/address/filtered.json", last.path)
	require.Contains(t, last.query, "private=false")
	require.Contains(t, last.query, "search=10.0.")
}

const (
	addressID     = "0123456789abcdef0123456789abcdef"
	addressPath   = "/api/ipam/v1/address.json"
	addressObject = `{"identifier":"` + addressID + `","name":"10.0.0.4","status":"Inactive"}`
)

func TestAddressWrites(t *testing.T) {
	for _, tt := range []struct {
		name                         string
		args                         []string
		method, path, body, response string
		code                         int
	}{
		{name: "create", args: []string{"create", "--prefix", addressID, "--address", "10.0.0.4"}, method: "POST", path: addressPath, body: `{"prefix":"` + addressID + `","name":"10.0.0.4","role":"Default"}`, response: addressObject},
		{name: "random reservation", args: []string{"reserve", "--location", addressID, "--vlan", addressID, "--prefix", addressID, "--for", "30m", "--count", "2", "--ip-version", "4"}, method: "POST", path: "/api/ipam/v1/address/reserve/ip/count.json", body: `{"location_identifier":"` + addressID + `","vlan_identifier":"` + addressID + `","prefix_identifier":"` + addressID + `","reservation_period":1800,"count":2,"ip_version":4}`, response: `{"data":[{"identifier":"a-1","text":"10.0.0.4"}]}`},
		{name: "specific reservation", args: []string{"reserve", "--location", addressID, "--vlan", addressID, "--ip", "10.0.0.4,10.0.0.5"}, method: "POST", path: "/api/ipam/v1/address/reserve/ip/specific.json", body: `{"location_identifier":"` + addressID + `","vlan_identifier":"` + addressID + `","ips":["10.0.0.4","10.0.0.5"]}`, response: `{"data":[{"identifier":"a-1","text":"10.0.0.4"}]}`},
		{name: "empty reservation", args: []string{"reserve", "--location", addressID, "--vlan", addressID}, method: "POST", path: "/api/ipam/v1/address/reserve/ip/count.json", body: `{"location_identifier":"` + addressID + `","vlan_identifier":"` + addressID + `","count":1}`, response: `{"data":[]}`, code: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, tt.response)
			_, _, err := run(t, append([]string{"address", "--token", "tok", "--api-base-url", srv.URL}, tt.args...)...)
			require.Equal(t, tt.code, errmap.ExitCode(err), "%v", err)
			require.Equal(t, tt.method, last.method)
			require.Equal(t, tt.path, last.path)
			require.Empty(t, last.query)
			require.JSONEq(t, tt.body, last.body)
		})
	}
}

func TestAddressGetAndDeleteByIP(t *testing.T) {
	for _, tt := range []struct {
		verb, input string
		methods     []string
		code        int
	}{
		{verb: "get", methods: []string{"GET", "GET", "GET"}},
		{verb: "delete", input: "yes\n", methods: []string{"GET", "GET", "GET", "DELETE"}},
		{verb: "delete", input: "no\n", methods: []string{"GET", "GET", "GET"}, code: errmap.ExitCanceled},
	} {
		t.Run(tt.verb+tt.input, func(t *testing.T) {
			isolate(t)
			seen := make(chan string, 8)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen <- r.Method
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case addressPath:
					assert.Equal(t, "10.0.0.4", r.URL.Query().Get("search"))
					if r.URL.Query().Get("page") == "1" {
						_, _ = io.WriteString(w, `{"data":{"data":[`+addressObject+`]}}`)
						return
					}
					_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
				case addressPath + "/" + addressID:
					if r.Method == http.MethodDelete {
						w.WriteHeader(http.StatusNoContent)
						return
					}
					_, _ = io.WriteString(w, addressObject)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			out, notices, err := runWithInput(t, tt.input, "addresses", tt.verb, "10.0.0.4", "--token", "tok", "--api-base-url", srv.URL)
			require.Equal(t, tt.code, errmap.ExitCode(err), "%v", err)
			if tt.verb == "delete" {
				require.Contains(t, notices, `"10.0.0.4" (`+addressID+`)`)
				require.Equal(t, tt.code == 0, strings.Contains(notices, "started deletion of address"))
			} else {
				require.Contains(t, out, "10.0.0.4")
			}
			close(seen)
			var methods []string
			for method := range seen {
				methods = append(methods, method)
			}
			require.Equal(t, tt.methods, methods)
		})
	}
}

func TestAddressRejectsEmptyListFilters(t *testing.T) {
	for _, flag := range []string{"search", "prefix", "vlan", "location", "status", "organization", "role", "rdns", "ip-version", "private"} {
		t.Run(flag, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, `{}`)
			_, _, err := run(t, "address", "list", "--"+flag+"=", "--token", "tok", "--api-base-url", srv.URL)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err), "%v", err)
			require.Empty(t, last.path)
		})
	}
}

func TestAddressCreateResolvesPrefixAndWaits(t *testing.T) {
	isolate(t)
	var seen []request
	srv := recordingServer(t, &seen, `{"data":[{"identifier":"`+addressID+`","name":"10.0.0.0/24"}]}`, `{"data":[]}`, addressObject, addressObject)
	out, notices, err := run(t, "address", "create", "-o", "json", "--prefix", "10.0.0.0/24", "--address", "10.0.0.4", "--wait", "--token", "tok", "--api-base-url", srv)
	require.NoError(t, err)
	require.Contains(t, notices, "waiting for address")
	require.Contains(t, out, `"status": "Inactive"`)
	require.Len(t, seen, 4)
	require.Equal(t, "/api/ipam/v1/prefix.json", seen[0].path)
	require.Contains(t, seen[0].query, "search=10.0.0.0%2F24")
	require.Equal(t, http.MethodPost, seen[2].method)
	require.Equal(t, addressPath, seen[2].path)
	require.JSONEq(t, `{"prefix":"`+addressID+`","name":"10.0.0.4","role":"Default"}`, seen[2].body)
	require.Equal(t, http.MethodGet, seen[3].method)
	require.Equal(t, addressPath+"/"+addressID, seen[3].path)
}

func TestAddressUpdateReadsBack(t *testing.T) {
	for _, tt := range []struct {
		name, rdns, result string
		status             int
		warn               bool
	}{
		{"clear", "", "null", http.StatusOK, false},
		{"clear not applied", "", `"old.example.com"`, http.StatusOK, true},
		{"not applied", "cli-test.example.com", "null", http.StatusOK, true},
		{"normalized name", "cli-test.example.com", `"CLI-TEST.EXAMPLE.COM."`, http.StatusOK, false},
		{"read failed", "cli-test.example.com", "null", http.StatusForbidden, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				assert.Equal(t, addressPath+"/"+addressID, r.URL.Path)
				if r.Method == http.MethodPut {
					b, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					assert.JSONEq(t, fmt.Sprintf(`{"rdns_name":%q,"description_customer":"","role":"Router"}`, tt.rdns), string(b))
					_, _ = io.WriteString(w, `{"identifier":"`+addressID+`","rdns_name":null}`)
					return
				}
				assert.Equal(t, http.MethodGet, r.Method)
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, `{"identifier":"`+addressID+`","name":"10.0.0.4","rdns_name":`+tt.result+`}`)
			}))
			defer srv.Close()
			out, notices, err := run(t, "address", "update", addressID, "--rdns", tt.rdns, "--description=", "--role", "router", "-o", "json", "--token", "tok", "--api-base-url", srv.URL)
			if tt.status != http.StatusOK {
				require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
				require.ErrorContains(t, err, "update was applied")
				return
			}
			require.NoError(t, err)
			require.Contains(t, out, `"name": "10.0.0.4"`)
			require.Equal(t, tt.warn, strings.Contains(notices, "its reverse DNS name is"))
		})
	}
}
