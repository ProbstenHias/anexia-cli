package cli_test

import (
	"net/http"
	"net/http/httptest"

	"testing"

	"github.com/stretchr/testify/require"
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
