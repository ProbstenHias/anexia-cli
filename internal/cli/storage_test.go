package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStorageReadByID(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ noun, path string }{{"region", "region"}, {"backend", "s3_backend"}} {
		t.Run(tc.noun, func(t *testing.T) {
			isolate(t)
			srv, req := server(t, 200, `{"identifier":"`+id+`","name":"test storage","backend_password":"never show this"}`)
			out, _, err := run(t, "storage", tc.noun, "get", id, "-o", "json", "--api-base-url", srv.URL, "--token", "test-token")
			require.NoError(t, err)
			require.Equal(t, "GET", req.method)
			require.Equal(t, "/api/object_storage/v2/"+tc.path+"/"+id, req.path)
			require.Contains(t, out, "test storage")
			require.NotContains(t, out, "never show this")
		})
	}
}
