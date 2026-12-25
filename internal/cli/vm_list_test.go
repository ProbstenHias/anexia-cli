package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestVMListLocation(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		first := r.URL.Query().Get("page") == "1"
		switch {
		case r.URL.Path == "/api/core/v1/location.json" && first:
			_, _ = fmt.Fprintf(w, `{"data":{"data":[{"identifier":%q,"code":"ANX04","name":"Vienna"},{"identifier":"other","code":"ANX08","name":"Graz"},{"identifier":"bare","code":"","name":"Nocode"}]}}`, id)
		case r.URL.Path == "/api/core/v1/location.json":
			_, _ = fmt.Fprint(w, `{"data":{"data":[]}}`)
		case !first:
			_, _ = fmt.Fprint(w, `{"data":[]}`)
		case r.URL.Path == "/api/vsphere/v1/search/by_tags.json" && r.URL.Query().Get("tags") == "prod":
			_, _ = fmt.Fprint(w, `{"data":[{"name":"tagged","location_code":"ANX04"},{"name":"elsewhere","location_code":"ANX08"}]}`)
		case r.URL.Path == "/api/vsphere/v1/search/by_name.json" && r.URL.Query().Get("name") == "%web%":
			_, _ = fmt.Fprint(w, `{"data":[{"name":"elsewhere","location_code":"ANX08"},{"name":"web-1","location_code":"ANX04"},{"name":"web-2","location_code":"ANX04"}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for _, tt := range []struct {
		name string
		args []string
		want string
		exit int
	}{
		{"code", []string{"--location", "anx04", "--name", "web"}, "web-1\nweb-2\n", errmap.ExitOK},
		{"name", []string{"--location", "Vienna", "--name", "web"}, "web-1\nweb-2\n", errmap.ExitOK},
		{"ID", []string{"--location", id, "--name", "web"}, "web-1\nweb-2\n", errmap.ExitOK},
		{"limit after filtering", []string{"--location", "ANX04", "--name", "web", "--limit", "1"}, "web-1\n", errmap.ExitOK},
		{"tag", []string{"--location", "ANX04", "--tag", "prod"}, "tagged\n", errmap.ExitOK},
		{"unknown location", []string{"--location", "nowhere"}, "", errmap.ExitNotFound},
		{"unknown ID", []string{"--location", "ffffffffffffffffffffffffffffffff"}, "", errmap.ExitNotFound},
		{"location without a code", []string{"--location", "Nocode"}, "", errmap.ExitError},
		{"empty location", []string{"--location", ""}, "", errmap.ExitUsage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			out, _, err := run(t, append([]string{"--token", "tok", "--api-base-url", srv.URL, "-o", "tsv", "--no-headers", "vm", "list"}, tt.args...)...)
			require.Equal(t, tt.exit, errmap.ExitCode(err), "%v", err)
			require.Equal(t, tt.want, firstFields(out))
		})
	}
}

func firstFields(tsv string) string {
	var fields strings.Builder
	for line := range strings.Lines(tsv) {
		name, _, _ := strings.Cut(line, "\t")
		fields.WriteString(name + "\n")
	}
	return fields.String()
}
