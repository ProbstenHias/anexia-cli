package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStorageListAcceptedAttributes(t *testing.T) {
	for _, tc := range []struct{ noun, path, attributes string }{
		{"bucket", "bucket", "state backend tenant region object_count object_size versioning_active object_lock_lifetime description"},
		{"endpoint", "endpoint", ""},
		{"region", "region", "description backend"},
		{"key", "key", "state backend tenant user expiry_date description"},
		{"tenant", "tenant", "state backend remote_id suffix description quota usage latest_sync"},
		{"user", "user", "user_name state full_name enabled backend tenant"},
		{"backend", "s3_backend", "latest_sync"},
	} {
		t.Run(tc.noun, func(t *testing.T) {
			isolate(t)
			const item = `{"identifier":"test-id","name":"example","user_name":"example","state":{"id":"ok","title":"OK","type":0}}`
			path := "/api/object_storage/v2/" + tc.path
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || (r.URL.Path != path && r.URL.Path != path+"/test-id") {
					http.NotFound(w, r)
					return
				}
				accepted := " resource_pools updated_at created_at identifier name " + tc.attributes + " "
				attributes := r.URL.Query().Get("attributes")
				if attributes == "" && (r.URL.Path == path || tc.noun == "bucket") {
					t.Error("missing attributes")
				}
				for _, attr := range strings.Split(attributes, ",") {
					if attr != "" && !strings.Contains(accepted, " "+attr+" ") {
						http.Error(w, "unknown attribute: "+attr, 400)
						return
					}
				}
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != path {
					_, _ = io.WriteString(w, item)
					return
				}
				if r.URL.Query().Get("page") == "1" {
					_, _ = io.WriteString(w, `{"page":1,"total_items":1,"total_pages":1,"limit":100,"data":[`+item+`]}`)
					return
				}
				_, _ = io.WriteString(w, `{"page":2,"total_items":1,"total_pages":1,"limit":100,"data":[]}`)
			}))
			defer srv.Close()
			out, _, err := run(t, "--api-base-url", srv.URL, "--token", "test-token", "storage", tc.noun, "list", "--limit", "1")
			require.NoError(t, err)
			require.Contains(t, out, "example")
			out, _, err = run(t, "--api-base-url", srv.URL, "--token", "test-token", "storage", tc.noun, "get", "EXAMPLE")
			require.NoError(t, err)
			require.Contains(t, out, "example")
		})
	}
}
