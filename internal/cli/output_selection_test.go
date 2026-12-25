package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestOutputSelection(t *testing.T) {
	isolate(t)
	srv, _ := pagedLocations(t)
	for _, tt := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"json fields", []string{"-o", "json", "--query", ".[0].city_code"}, "\"VIE\"\n"},
		{"yaml fields", []string{"-o", "yaml", "--query", ".[0] | {city_code}"}, "city_code: VIE\n"},
		{"multiple results", []string{"-o", "json", "--query", ".[].code"}, "[\n  \"ANX04\",\n  \"ANX63\"\n]\n"},
		{"exact integer", []string{"-o", "yaml", "--query", "12345678901234567890123"}, "12345678901234567890123\n"},
		{"halt", []string{"-o", "json", "--query", ".[0].code, halt"}, "\"ANX04\"\n"},
		{"null", []string{"-o", "json", "--query", ".[0].missing"}, "null\n"},
		{"tsv order", []string{"-o", "tsv", "--columns", "code, name"}, "code\tname\nANX04\tVienna\nANX63\tFrankfurt\n"},
		{"table order", []string{"--columns", "code,name"}, "CODE    NAME\nANX04   Vienna\nANX63   Frankfurt\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := run(t, append([]string{"location", "list", "--token", "tok", "--api-base-url", srv.URL}, tt.flags...)...)
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

func TestOutputSelectionBeforeRequests(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		name    string
		args    []string
		message string
	}{
		{"syntax before create", []string{"prefix", "create", "--location", id, "--size", "/29", "--ip-version", "4", "--type", "public", "--new-vlan", "-o", "json", "--query", ".["}, "invalid --query"},
		{"columns before update", []string{"dns", "record", "update", "example.com", id, "--ttl", "600", "--columns", "not-a-column"}, "valid columns: identifier, name, type, rdata, ttl"},
		{"no selection before delete", []string{"prefix", "delete", id, "--yes", "--columns", "name"}, "does not support --query or --columns"},
		{"query requires structured", []string{"location", "list", "--query", "."}, "-o json or -o yaml"},
		{"columns require tabular", []string{"location", "list", "-o", "yaml", "--columns", "name"}, "-o table or -o tsv"},
		{"undefined function", []string{"location", "list", "-o", "json", "--query", "unknown_function"}, "invalid --query"},
		{"empty query", []string{"location", "list", "-o", "json", "--query="}, "invalid --query"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, last := server(t, http.StatusOK, twoLocations)
			_, _, err := run(t, append(tt.args, "--token", "tok", "--api-base-url", srv.URL)...)
			require.Empty(t, last.method, "sent a request before rejecting output selection")
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, tt.message)
		})
	}
}

func TestOutputSelectionKeepsResultOfSuccessfulMutation(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	for _, query := range []string{". + 1", "nan"} {
		t.Run(query, func(t *testing.T) {
			srv, last := server(t, http.StatusOK, `{"identifier":"`+id+`"}`)
			out, _, err := run(t, "prefix", "create", "--location", id, "--size", "/29", "--ip-version", "4", "--type", "public", "--new-vlan", "--token", "tok", "--api-base-url", srv.URL, "-o", "json", "--query", query)
			require.Equal(t, http.MethodPost, last.method)
			require.Contains(t, out, id)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, "the request succeeded, but evaluating --query failed")
		})
	}
}

func TestOutputSelectionColumnWithSpace(t *testing.T) {
	isolate(t)
	const id = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/vsphere/v1/info.json/" + id + "/info":
			_, _ = fmt.Fprint(w, "{\"identifier\":\"0123456789abcdef0123456789abcdef\",\"name\":\"Web\"}")
		case "/api/vsphere/v1/powercontrol.json/" + id + "/info":
			_, _ = fmt.Fprint(w, "\"VM_POWER_STATE_POWERED_ON\"")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	out, _, err := run(t, "vm", "get", id, "--token", "tok", "--api-base-url", srv.URL, "-o", "tsv", "--columns", "POWER STATE, name")
	require.NoError(t, err)
	require.Equal(t, "power state\tname\nPOWERED_ON\tWeb\n", out)
}

func TestOutputSelectionKeepsAPINumbersExact(t *testing.T) {
	isolate(t)
	srv, _ := server(t, http.StatusOK, "[{\"identifier\":\"rec-1\",\"name\":\"www\",\"type\":\"A\",\"ttl\":9007199254740993}]")
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			out, _, err := run(t, "dns", "record", "list", "example.com", "--token", "tok", "--api-base-url", srv.URL, "-o", format, "--query", ".[0].ttl")
			require.NoError(t, err)
			require.Equal(t, "9007199254740993\n", out)
		})
	}
}
