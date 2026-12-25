package command_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anexia/go-anxsdk/paging"
	v1 "github.com/anexia/go-anxsdk/v1/common"
	sdkcore "github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"go.anx.io/go-anxcloud/pkg/api"
	core "go.anx.io/go-anxcloud/pkg/apis/core/v1"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func TestWalk(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                  string
		limit, missing, calls int
		want                  []int
	}{
		{"ignore totals and short pages", 0, 0, 3, []int{1, 2, 3, 4}},
		{"limit across pages", 3, 0, 2, []int{1, 2, 3}},
		{"later not found", 0, 2, 2, []int{1, 2}},
		{"first not found", 0, 1, 1, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var notices bytes.Buffer
			calls := 0
			fetch := func(_ context.Context, p paging.Params) (paging.PagedResponse[int], error) {
				calls++
				require.Equal(t, 100, p.Limit)
				require.Equal(t, calls, p.Page)
				if p.Page == tt.missing {
					return paging.PagedResponse[int]{}, &v1.APIError{StatusCode: 404}
				}
				res := paging.PagedResponse[int]{TotalPages: 1}
				if p.Page < 3 {
					res.Data = []int{p.Page*2 - 1, p.Page * 2}
				}
				return res, nil
			}
			got, err := command.Walk(t.Context(), &notices, tt.limit, command.SDKPage(fetch))
			if tt.missing == 1 {
				require.Equal(t, errmap.ExitNotFound, errmap.ExitCode(err))
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.calls, calls)
			require.Equal(t, tt.missing == 2, strings.Contains(notices.String(), "warning:"))
		})
	}
}

func TestWalkPagesSDKSize(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "1000" {
			t.Errorf("query = %s, want limit=1000", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		body := `{"data":{"data":[]}}`
		if r.URL.Query().Get("page") == "1" {
			body = `{"data":{"data":[{"identifier":"one"}]}}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	sdk, err := anx.NewSDK(anx.Options{Token: "test", BaseURL: srv.URL})
	require.NoError(t, err)
	var notices bytes.Buffer
	items, err := command.WalkPages(t.Context(), &notices, 0, 1000, command.SDKPage(sdk.V1().Core().Locations().ListPageFetcher(sdkcore.LocationListParams{})))
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, notices.String())
}

func TestWalkBackstop(t *testing.T) {
	t.Parallel()
	_, err := command.Walk(t.Context(), io.Discard, 0, func(_ context.Context, _, _ int) ([]int, error) {
		return []int{1}, nil
	})
	require.ErrorContains(t, err, "1000")
}

func TestResolve(t *testing.T) {
	t.Parallel()
	const hex = "0123456789aBCDEF0123456789abcdef"
	for _, tt := range []struct {
		input, want string
		code        int
	}{
		{hex, hex, 0}, {"anx04", "one", 0}, {"TWO", "two", 0}, {"berlin", "", 2}, {"ber", "", 4},
	} {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got, err := command.Resolve(t.Context(), "location", tt.input, func(context.Context) ([]command.Identity, error) {
				require.NotEqual(t, hex, tt.input)
				return []command.Identity{{ID: "one", Name: "Berlin", Code: "ANX04"}, {ID: "two", Name: "Berlin", Code: "ANX05"}}, nil
			})
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.code, errmap.ExitCode(err))
			if tt.code == 2 {
				require.ErrorContains(t, err, `"Berlin" (one)`)
				require.ErrorContains(t, err, `"Berlin" (two)`)
			}
		})
	}
}

func TestLocationListsAndLegacyAdapter(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		data := `[]`
		if r.URL.Query().Get("page") == "1" {
			switch r.URL.Path {
			case "/api/core/v1/location.json":
				data = `[{"identifier":"core-id","code":"ANX04"}]`
			case "/api/vsphere/v1/provisioning/location.json":
				data = `[{"id":"provisioning-id","code":"ANX04"}]`
			default:
				t.Errorf("unexpected path %q", r.URL.Path)
			}
		}
		if r.URL.Path == "/api/core/v1/location.json" {
			_, _ = fmt.Fprintf(w, `{"data":{"page":1,"total_pages":1,"data":%s}}`, data)
			return
		}
		_, _ = fmt.Fprintf(w, `{"page":1,"total_pages":1,"data":%s}`, data)
	}))
	defer srv.Close()
	opts := anx.Options{Token: "test-token", BaseURL: srv.URL}
	sdk, err := anx.NewSDK(opts)
	require.NoError(t, err)
	id, err := command.CoreLocation(t.Context(), io.Discard, sdk, "anx04")
	require.NoError(t, err)
	require.Equal(t, "core-id", id)
	id, err = command.VSphereLocation(t.Context(), io.Discard, sdk, "anx04")
	require.NoError(t, err)
	require.Equal(t, "provisioning-id", id)

	legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("expected limit=100: %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"page":1,"limit":100,"total_pages":1,"total_items":1,"data":[{"identifier":"old-id"}]}`)
	}))
	defer legacySrv.Close()
	opts.BaseURL = legacySrv.URL
	a, err := anx.NewAPI(opts)
	require.NoError(t, err)
	items, err := command.Walk(t.Context(), io.Discard, 1, command.LegacyPage[core.Location](a, &core.Location{}))
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "old-id", items[0].Identifier)
}

func TestPathID(t *testing.T) {
	t.Parallel()
	got, err := command.PathID("VLAN", "a b?#%")
	require.NoError(t, err)
	require.Equal(t, "a%20b%3F%23%25", got)
	for _, value := range []string{"", "..", "a/b", "a\\b", "a\x00b"} {
		_, err := command.PathID("VLAN", value)
		require.ErrorIs(t, err, errmap.ErrUsage)
	}
}

func TestWait(t *testing.T) {
	t.Parallel()
	var progress bytes.Buffer
	err := command.Poll(t.Context(), &progress, "VLAN", 50*time.Millisecond, time.Hour, func(context.Context) (bool, error) {
		return false, nil
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "--wait-timeout")
	require.Contains(t, progress.String(), "VLAN")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = command.Poll(ctx, io.Discard, "VLAN", time.Hour, time.Hour, func(context.Context) (bool, error) {
		t.Error("polled after cancellation")
		return false, nil
	})
	require.ErrorIs(t, err, context.Canceled)
	c := &cobra.Command{}
	enabled, timeout := command.WaitFlags(c)
	require.Equal(t, 15*time.Minute, *timeout)
	require.NoError(t, c.ParseFlags([]string{"--wait", "--wait-timeout=2m"}))
	require.True(t, *enabled)
	require.Equal(t, 2*time.Minute, *timeout)
}

func TestPollDeadlineDuringRequest(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer srv.Close()
	err := command.Poll(t.Context(), io.Discard, "VLAN", 50*time.Millisecond, time.Hour, func(ctx context.Context) (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, http.NoBody)
		if err != nil {
			return false, err
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			return false, err
		}
		return true, res.Body.Close()
	})
	require.ErrorContains(t, err, "--wait-timeout")
	require.Equal(t, errmap.ExitTimeout, errmap.ExitCode(err))
}

func TestPollRetriesSDKRequestTimeout(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	sdk, err := anx.NewSDK(anx.Options{Token: "test", BaseURL: srv.URL, Timeout: 100 * time.Millisecond})
	require.NoError(t, err)
	fetch := sdk.V1().Core().Locations().ListPageFetcher(sdkcore.LocationListParams{})
	err = command.Poll(t.Context(), io.Discard, "location", time.Second, time.Millisecond, func(ctx context.Context) (bool, error) {
		_, err := fetch(ctx, paging.NewParams(1, 1))
		return err == nil, err
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, calls.Load())
}

func TestPollKeepsCheckResultAtDeadline(t *testing.T) {
	t.Parallel()
	checkErr := errors.New("check failed")
	for _, want := range []error{nil, checkErr, context.DeadlineExceeded} {
		t.Run(fmt.Sprint(want), func(t *testing.T) {
			t.Parallel()
			err := command.Poll(t.Context(), io.Discard, "VLAN", 15*time.Millisecond, time.Hour, func(ctx context.Context) (bool, error) {
				<-ctx.Done()
				return want == nil, want
			})
			require.ErrorIs(t, err, want)
			if errors.Is(want, context.DeadlineExceeded) {
				require.ErrorIs(t, err, command.ErrWaitTimeout)
			}
		})
	}
}

func TestPollRetriesTransientErrors(t *testing.T) {
	t.Parallel()
	u, err := url.Parse("https://engine.test/vlan")
	require.NoError(t, err)
	for _, tt := range []struct {
		err   error
		calls int
	}{
		{api.NewHTTPError(http.StatusServiceUnavailable, http.MethodGet, u, nil), 2},
		{fmt.Errorf("reading: %w", context.DeadlineExceeded), 2},
		{api.NewHTTPError(http.StatusForbidden, http.MethodGet, u, nil), 1},
	} {
		calls := 0
		err := command.Poll(t.Context(), io.Discard, "VLAN", time.Minute, time.Millisecond, func(context.Context) (bool, error) {
			calls++
			if calls == 1 {
				return false, tt.err
			}
			return true, nil
		})
		require.Equal(t, tt.calls, calls)
		require.Equal(t, tt.calls == 1, err != nil)
	}
	failed := api.NewHTTPError(http.StatusBadGateway, http.MethodGet, u, nil)
	err = command.Poll(t.Context(), io.Discard, "VLAN", 50*time.Millisecond, time.Hour, func(context.Context) (bool, error) { return false, failed })
	require.Equal(t, errmap.ExitTimeout, errmap.ExitCode(err))
	require.ErrorContains(t, err, failed.Error())
}

func TestReadInput(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "input")
	require.NoError(t, os.WriteFile(path, []byte("file\n"), 0o600))
	for _, tt := range []struct{ path, want string }{{path, "file\n"}, {"-", "stdin\n"}} {
		got, err := command.ReadInput(strings.NewReader("stdin\n"), tt.path)
		require.NoError(t, err)
		require.Equal(t, tt.want, string(got))
	}
}

type env struct{}

func (env) Writer(out io.Writer) (*output.Writer, error) {
	return output.NewWriter(out, output.Format("json")), nil
}

func (env) Context(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, time.Minute)
}
func (env) Fail(err error) error { return err }
func (env) AssumeYes() bool      { return false }

func TestVerbs(t *testing.T) {
	t.Parallel()
	columns := []resource.Column[string]{{Name: "name", Value: func(v *string) string { return *v }}}
	for _, tt := range []struct{ verb, want string }{{"list", "[\"VLAN\"]"}, {"get", `"VLAN"`}, {"create", `"VLAN"`}, {"update", `"VLAN"`}, {"delete", ""}} {
		t.Run(tt.verb, func(t *testing.T) {
			t.Parallel()
			var cmd *cobra.Command
			var args []string
			var deleted bool
			withID := func(_ context.Context, _ *cobra.Command, name string) (string, error) {
				return name, nil
			}
			switch tt.verb {
			case "list":
				args = []string{"--limit=1"}
				cmd = command.List(env{}, "VLANs", columns, func(_ context.Context, _ *cobra.Command, limit int) ([]string, error) {
					require.Equal(t, 1, limit)
					return []string{"VLAN"}, nil
				})
			case "get":
				args = []string{"VLAN"}
				cmd = command.Get(env{}, "VLAN", columns, withID)
			case "create":
				cmd = command.Create(env{}, "VLAN", columns, func(context.Context, *cobra.Command) (string, error) { return "VLAN", nil })
			case "update":
				args = []string{"VLAN"}
				cmd = command.Update(env{}, "VLAN", columns, withID)
			case "delete":
				args = []string{"VLAN"}
				cmd = command.Delete(env{}, "VLAN", false, func(_ context.Context, _ *cobra.Command, name string) (command.Identity, error) {
					return command.Identity{Name: name, ID: "vlan-id"}, nil
				}, func(_ context.Context, _ *cobra.Command, id string) error {
					deleted = id == "vlan-id"
					return nil
				})
			}
			var out, notices bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&notices)
			cmd.SetIn(strings.NewReader("yes\n"))
			cmd.SetArgs(args)
			require.NoError(t, cmd.ExecuteContext(t.Context()))
			if tt.want != "" {
				require.JSONEq(t, tt.want, out.String())
			} else {
				require.True(t, deleted)
				require.Contains(t, notices.String(), `"VLAN" (vlan-id)`)
				require.Contains(t, notices.String(), `deleted VLAN "VLAN" (vlan-id)`)
			}
		})
	}
}

func TestDeleteMessage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"x"}, "started deletion of VLAN"},
		{[]string{"x", "--wait"}, "deleted VLAN"},
	} {
		cmd := command.Delete(env{}, "VLAN", true, func(context.Context, *cobra.Command, string) (command.Identity, error) {
			return command.Identity{ID: "x"}, nil
		}, func(context.Context, *cobra.Command, string) error { return nil })
		command.WaitFlags(cmd)
		var notices bytes.Buffer
		cmd.SetErr(&notices)
		cmd.SetIn(strings.NewReader("yes\n"))
		cmd.SetArgs(tt.args)
		require.NoError(t, cmd.ExecuteContext(t.Context()))
		require.Contains(t, notices.String(), tt.want)
	}
}

func TestRequired(t *testing.T) {
	t.Parallel()
	c := &cobra.Command{Use: "create", SilenceErrors: true, SilenceUsage: true, RunE: func(*cobra.Command, []string) error {
		t.Error("ran without required flag")
		return nil
	}}
	c.Flags().String("name", "", "VLAN name")
	command.Required(c, "name")
	require.Contains(t, c.UsageString(), "VLAN name (required)")
	c.SetArgs(nil)
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(c.ExecuteContext(t.Context())))
}

func TestPollContinuesAfterTransportExhaustsRateLimitRetries(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "0")
		if requests.Add(1) <= 4 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, "[]")
	}))
	defer srv.Close()
	engine, err := anx.NewClient(anx.Options{BaseURL: srv.URL, Token: "fake", Timeout: time.Second})
	require.NoError(t, err)
	checks := 0
	err = command.Poll(t.Context(), io.Discard, "resource", time.Second, time.Millisecond, func(ctx context.Context) (bool, error) {
		checks++
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/test", nil)
		require.NoError(t, err)
		response, err := engine.Do(req)
		if response != nil {
			_ = response.Body.Close()
		}
		return err == nil, err
	})
	require.NoError(t, err)
	require.Equal(t, int32(5), requests.Load())
	require.Equal(t, 2, checks)
}
