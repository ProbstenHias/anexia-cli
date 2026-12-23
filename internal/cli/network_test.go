package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

const twoPrefixes = `{"data":[
  {"identifier":"p-1","name":"10.0.0.0/24","description_customer":"office"},
  {"identifier":"p-2","name":"10.0.1.0/24","description_customer":"lab"}
]}`

const noPrefixes = `{"data":[]}`

// Prefixes are writable in go-anxcloud's legacy ipam client, so the noun offers
// the same five verbs a registry-driven noun does.
func TestNetworkPrefixHasEveryVerb(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t, "prefix")
	require.NoError(t, err)
	for _, verb := range []string{"list", "get", "create", "update", "delete"} {
		require.Contains(t, stdout, verb)
	}
}

// A user reading `create --help` must learn what --create-empty really does:
// go-anxcloud's integration test pins the Engine behavior for an IPv4 prefix
// to "only network, broadcast and router addresses are created", not
// "addresses inactive". IPv6 has no broadcast address, so the help must not
// promise one unconditionally.
func TestNetworkPrefixCreateHelpExplainsCreateEmpty(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t, "prefix", "create", "--help")
	require.NoError(t, err)
	require.Contains(t, stdout, "only the infrastructure addresses (network, broadcast and router for IPv4)")
	require.NotContains(t, stdout, "inactive")
}

// The prefix client query-escapes the search term itself, so the CLI must pass
// it through untouched or the escaping ends up doubled on the wire.
func TestNetworkPrefixListSearchIsEscapedExactlyOnce(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, twoPrefixes)

	_, _, err := run(t, "prefix", "list", "--limit", "1",
		"--search", "a b&c", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, last.query, "search=a+b%26c")
	require.NotContains(t, last.query, "%2526")
}

// The Engine's prefix create takes the location, the IP version, the prefix
// type and the netmask; go-anxcloud's legacy Create struct is the contract, so
// the whole body is pinned and nothing the Engine assigns (identifier, name)
// rides along.
func TestNetworkPrefixesPluralAlias(t *testing.T) {
	isolate(t)
	srv, _ := server(t, http.StatusOK, twoPrefixes)

	stdout, _, err := run(t, "prefixes", "list", "--limit", "1", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, stdout, "10.0.0.0/24")
}

func TestNetworkListAllCarriesFiltersAcrossPages(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPath string
		wantQry  string
		body     func(page int) string
		empty    string
	}{
		{
			name:     "prefix keeps its search term",
			args:     []string{"prefix", "list", "--search", "10.0."},
			wantPath: "/api/ipam/v1/prefix.json",
			wantQry:  "search=10.0.",
			body: func(page int) string {
				return fmt.Sprintf(`{"data":[{"identifier":"p-%d","name":"10.0.%d.0/24"}]}`, page, page)
			},
			empty: noPrefixes,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)

			const lastPage = 2

			var seen []string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				page, err := strconv.Atoi(r.URL.Query().Get("page"))
				require.NoError(t, err)

				seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)

				w.Header().Set("Content-Type", "application/json")

				if page > lastPage {
					_, _ = w.Write([]byte(tt.empty))

					return
				}

				_, _ = w.Write([]byte(tt.body(page)))
			}))
			t.Cleanup(srv.Close)

			args := slices.Clone(tt.args)
			args = append(args, "-o", "json",
				"--token", "tok", "--api-base-url", srv.URL)

			stdout, _, err := run(t, args...)
			require.NoError(t, err)

			var got []struct {
				Identifier string `json:"identifier"`
			}
			require.NoError(t, json.Unmarshal([]byte(stdout), &got))
			require.Len(t, got, lastPage, "the walk must collect every page")

			require.Len(t, seen, lastPage+1, "the walk ends on the first empty page")

			for _, req := range seen {
				require.Contains(t, req, tt.wantPath)
				require.Contains(t, req, tt.wantQry)
			}
		})
	}
}
