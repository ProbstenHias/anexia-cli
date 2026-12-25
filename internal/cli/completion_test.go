package cli_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ProbstenHias/anexia-cli/internal/cli"

	"github.com/stretchr/testify/require"
)

func TestShellCompletion(t *testing.T) {
	isolate(t)
	t.Run("output", func(t *testing.T) {
		out, stderr, err := run(t, "__complete", "vm", "list", "--output", "J")
		require.NoError(t, err)
		require.Equal(t, "json\n:4\n", out)
		require.Empty(t, stderr)
	})
	t.Run("location with explicit connection flags", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("page") == "1" {
				_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"loc1","name":"Berlin East","code":"ANX04"}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
		}))
		defer srv.Close()
		out, stderr, err := run(t, "__complete", "location", "get", "--token", "dummy", "--api-base-url", srv.URL, "ber")
		require.NoError(t, err)
		require.Equal(t, "Berlin East\tANX04\n:4\n", out)
		require.Empty(t, stderr)
	})
}

func TestLocalCompletion(t *testing.T) {
	isolate(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("token: one\naccounts:\n  work:\n    token: two\n"), 0o600))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"account", "use", "w"}, "work\n:4\n"},
		{[]string{"account", "remove", ""}, "default\nwork\n:4\n"},
		{[]string{"vm", "list", "--account", ""}, "default\nwork\n:4\n"},
		{[]string{"config", "get", "tok"}, "token\n:4\n"},
		{[]string{"config", "set", "token", ""}, ":4\n"},
	} {
		out, stderr, err := run(t, append([]string{"__complete", "--config", path}, tc.args...)...)
		require.NoError(t, err)
		require.Equal(t, tc.want, out)
		require.Empty(t, stderr)
	}
}

func TestCompletionHTTP(t *testing.T) {
	isolate(t)
	for _, tc := range []struct {
		name     string
		token    bool
		status   int
		slowPage int
		want     string
		calls    int
	}{
		{name: "no token", want: ":4\n"},
		{name: "server error", token: true, status: 500, want: ":4\n", calls: 1},
		{name: "slow first page", token: true, slowPage: 1, want: ":4\n", calls: 1},
		{name: "slow second page", token: true, slowPage: 2, want: "ANX01\tOffice 1\n:4\n", calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				if page == tc.slowPage {
					<-r.Context().Done()
					return
				}
				if tc.status != 0 {
					http.Error(w, "private server failure", tc.status)
					return
				}
				writeCompletionLocations(w, fmt.Sprintf(`{"identifier":"id%d","name":"Office %d","code":"ANX%02d"}`, page, page, page))
			}))
			defer srv.Close()
			args := []string{"__complete", "location", "get", "--debug", "--api-base-url", srv.URL}
			if tc.token {
				args = append(args, "--token", "test")
			}
			started := time.Now()
			assertCompletion(t, tc.want, append(args, "")...)
			require.Less(t, time.Since(started), 6*time.Second)
			require.EqualValues(t, tc.calls, calls.Load())
		})
	}
}

func TestCompletionConfigAndPagination(t *testing.T) {
	isolate(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.Header.Get("Authorization"); got != "Token test" {
			t.Errorf("wrong authorization scheme or token")
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		writeCompletionLocations(w, fmt.Sprintf(`{"identifier":"id%d","name":"Office %d","code":"ANX%02d"}`, page, page, page))
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "explicit.yaml")
	require.NoError(t, os.WriteFile(path, []byte("token: test\napi_base_url: "+srv.URL+"\n"), 0o600))
	var want strings.Builder
	for page := 1; page <= 10; page++ {
		fmt.Fprintf(&want, "ANX%02d\tOffice %d\n", page, page)
	}
	assertCompletion(t, want.String()+":4\n", "__complete", "location", "get", "--config", path, "anx")
	require.EqualValues(t, 10, calls.Load())
}

func TestCompletionUnsafeAndAmbiguousNames(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/vsphere/") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[]}`)
			return
		}
		if r.URL.Query().Get("page") != "1" {
			writeCompletionLocations(w, "")
			return
		}
		writeCompletionLocations(w, `{"identifier":"00000000000000000000000000000001","name":"Berlin","code":"ANX01"},
  {"identifier":"00000000000000000000000000000002","name":"berlin","code":"ANX02"},
  {"identifier":"00000000000000000000000000000003","name":"Bad\tline\nnext\r\u0007","code":"ANX03"}`)
	}))
	defer srv.Close()
	args := []string{"__complete", "location", "get", "--token", "test", "--api-base-url", srv.URL}
	assertCompletion(t, ":4\n", append(args, "ber")...)
	assertCompletion(t, ":4\n", append(args, "bad")...)
	suggestions, _, err := run(t, append(args, "0000")...)
	require.NoError(t, err)
	require.Equal(t, "00000000000000000000000000000001\tBerlin\n00000000000000000000000000000002\tberlin\n00000000000000000000000000000003\tBad line next\n:4\n", suggestions)
	for suggestion := range strings.SplitSeq(strings.TrimSuffix(suggestions, ":4\n"), "\n") {
		id, _, ok := strings.Cut(suggestion, "\t")
		if !ok {
			continue
		}
		out, _, err := run(t, "location", "get", "--token", "test", "--api-base-url", srv.URL, "-o", "json", id)
		require.NoError(t, err)
		require.Contains(t, out, id)
	}
}

func writeCompletionLocations(w http.ResponseWriter, items string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"data":{"data":[%s]}}`, items)
}

func assertCompletion(t *testing.T, want string, args ...string) {
	t.Helper()
	out, stderr, err := run(t, args...)
	require.NoError(t, err)
	require.Equal(t, want, out)
	require.Empty(t, stderr)
}

func TestCommandTreeCompletionOnlyReads(t *testing.T) {
	isolate(t)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("completion sent %s %s", r.Method, r.URL.Path)
		}
		http.Error(w, "fixture has no Engine data", http.StatusNotFound)
	}))
	defer srv.Close()
	engineID := "00000000000000000000000000000001"
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		path := strings.Fields(cmd.CommandPath())[1:]
		base := append([]string{"__complete"}, path...)
		base = append(base, "--token", "dummy", "--api-base-url", srv.URL)
		for _, name := range []string{"location", "type", "zone", "template", "api", "endpoint", "cluster", "vlan"} {
			f := cmd.Flags().Lookup(name)
			if f == nil || f.Value.Type() != "string" {
				continue
			}
			value := engineID
			if name == "type" {
				value = "templates"
			}
			base = append(base, "--"+name, value)
		}
		probe := func(args ...string) {
			t.Helper()
			_, stderr, err := run(t, append(slices.Clone(base), args...)...)
			require.NoError(t, err)
			require.Empty(t, stderr)
		}
		for i := range 3 {
			args := make([]string, i, i+1)
			for j := range args {
				args[j] = engineID
			}
			probe(append(args, "x")...)
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) { probe(engineID, "--"+f.Name+"=x") })
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(cli.NewRootCommand(cli.Deps{}))
	require.Positive(t, requests.Load())
}

func TestDNSRecordIDHasNoTypeCompletion(t *testing.T) {
	isolate(t)
	assertCompletion(t, ":4\n", "__complete", "dns", "record", "get", "example.test", "00000000000000000000000000000001", "")
}

func TestVMIPCompletionRequiresScope(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unscoped IP completion sent %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	assertCompletion(t, ":4\n", "__complete", "vm", "create", "--token", "test", "--api-base-url", srv.URL, "--ip", "")
}

func TestResourceTagCompletionKeepsSlashes(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "1" {
			_, _ = io.WriteString(w, `{"data":[{"identifier":"tag1","name":"env/prod"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[]}`)
	}))
	defer srv.Close()
	base := []string{"__complete", "resource", "--token", "test", "--api-base-url", srv.URL}
	assertCompletion(t, "env/prod\n:4\n", append(slices.Clone(base), "list", "--tag", "env")...)
	assertCompletion(t, ":4\n", append(slices.Clone(base), "tag", "add", "resource-id", "env")...)
}

func TestVMTemplateCompletionRespectsAmbiguity(t *testing.T) {
	isolate(t)
	const location = "00000000000000000000000000000001"
	srv, _ := server(t, 200, `[{"id":"first","name":"Linux","build":"b10"},{"id":"second","name":"Linux","build":"b10"},{"id":"older","name":"Linux","build":"b2"}]`)
	base := []string{"__complete", "vm", "template", "get", "--token", "test", "--api-base-url", srv.URL, "--location", location}
	assertCompletion(t, "first\tLinux\nsecond\tLinux\nolder\tLinux\n:4\n", append(slices.Clone(base), "")...)
	assertCompletion(t, "Linux\tolder\n:4\n", append(slices.Clone(base), "--build", "b2", "lin")...)
}

func TestVMIDCompletionFallsBackAfterSubstringMatch(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body := `{"data":[]}`
		if r.URL.Query().Get("page") == "1" {
			if r.URL.Query().Get("name") == "%de%" {
				body = `{"data":[{"identifier":"other","name":"node-1"}]}`
			} else {
				body = `{"data":[{"identifier":"deadbeef000000000000000000000000","name":"web"}]}`
			}
		}
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	assertCompletion(t, "deadbeef000000000000000000000000\tweb\n:4\n", "__complete", "vm", "get", "--token", "test", "--api-base-url", srv.URL, "de")
}
