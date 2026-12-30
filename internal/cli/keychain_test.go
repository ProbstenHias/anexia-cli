package cli_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestKeychainLoginPersistsMarker(t *testing.T) {
	path := isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token test-keychain-secret" {
			t.Error("unexpected authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	_, notes, err := runKeychain(t, &fakeKeychain{entries: map[string]string{}}, "login", "--token", "test-keychain-secret", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Contains(t, notes, "keychain")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(raw), "token_keychain:")
	require.NotContains(t, string(raw), "test-keychain-secret")
}

var errFakeKeychain = errors.New("backend must not echo test-keychain-secret")

type fakeKeychain struct {
	entries                      map[string]string
	reads, writes, deletes       int
	writeErr, readErr, deleteErr error
	onSet                        func()
}

func (f *fakeKeychain) Get(key string) (string, error) {
	f.reads++
	if f.readErr != nil {
		return "", f.readErr
	}
	if value, ok := f.entries[key]; ok {
		return value, nil
	}
	return "", errFakeKeychain
}

func (f *fakeKeychain) Set(key, value string) error {
	f.writes++
	if f.onSet != nil {
		f.onSet()
	}
	if f.writeErr != nil {
		return f.writeErr
	}
	f.entries[key] = value
	return nil
}

func (f *fakeKeychain) Cleanup(key string) error { return f.Delete(key) }

func (f *fakeKeychain) Delete(key string) error {
	f.deletes++
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.entries, key)
	return nil
}

func runKeychain(t *testing.T, k *fakeKeychain, args ...string) (string, string, error) {
	t.Helper()
	var out, notes bytes.Buffer
	cmd := cli.NewRootCommand(cli.Deps{Stdout: &out, Stderr: &notes, Keychain: k})
	cmd.SetArgs(args)
	err := cmd.Execute()
	require.NotContains(t, out.String()+notes.String()+errmap.Message(err), "test-keychain-secret")
	return out.String(), notes.String(), err
}

func TestKeychainAccountsAndFiles(t *testing.T) {
	path := isolate(t)
	k := &fakeKeychain{entries: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/probe" {
			_, _ = io.WriteString(w, r.Header.Get("Authorization")) //nolint:gosec // G705: httptest-only probe with synthetic authorization.
			return
		}
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	other := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("token: legacy-value\n"), 0o600))
	for _, tt := range []struct{ path, account, token string }{{path, "default", "one"}, {path, "work", "two"}, {other, "work", "three"}} {
		_, notes, err := runKeychain(t, k, "login", "--config", tt.path, "--account", tt.account, "--token", tt.token, "--api-base-url", srv.URL)
		require.NoError(t, err)
		require.Contains(t, notes, "keychain")
	}
	require.Len(t, k.entries, 3)
	for _, tt := range []struct{ path, account, token string }{{path, "default", "one"}, {path, "work", "two"}, {other, "work", "three"}} {
		out, _, err := runKeychain(t, k, "api", "GET", "/probe", "--config", tt.path, "--account", tt.account)
		require.NoError(t, err)
		require.Equal(t, "Token "+tt.token, out)
	}
	before := k.reads
	for _, args := range [][]string{{"config", "path"}, {"version"}, {"account", "list", "-o", "json"}, {"config", "view", "-o", "yaml"}, {"config", "get", "token"}, {"__complete", "account", "use", ""}} {
		out, _, err := runKeychain(t, k, args...)
		require.NoError(t, err)
		if args[0] == "account" || (args[0] == "config" && args[1] != "path") {
			require.Contains(t, out, "keychain")
		}
	}
	for _, flag := range []bool{true, false} {
		args := []string{"api", "GET", "/probe"}
		if flag {
			args = append(args, "--token", "override")
		} else {
			t.Setenv("ANEXIA_TOKEN", "override")
		}
		out, _, err := runKeychain(t, k, args...)
		require.NoError(t, err)
		require.Equal(t, "Token override", out)
	}
	t.Setenv("ANEXIA_TOKEN", "")
	require.Equal(t, before, k.reads)
	require.Equal(t, 3, k.writes)
	require.Zero(t, k.deletes)
	k.readErr = errFakeKeychain
	_, _, err := runKeychain(t, k, "api", "GET", "/probe")
	require.ErrorIs(t, err, errmap.ErrAuth)
	require.ErrorContains(t, err, "login")
	k.readErr = nil
	_, _, err = runKeychain(t, k, "config", "set", "token", "file-value")
	require.NoError(t, err)
	_, _, err = runKeychain(t, k, "logout", "--account", "work")
	require.NoError(t, err)
	_, _, err = runKeychain(t, k, "account", "remove", "work", "--config", other, "--yes")
	require.NoError(t, err)
	require.Empty(t, k.entries)
	require.Equal(t, 3, k.deletes)
}

func TestKeychainFallbackAndSaveFailure(t *testing.T) {
	path := isolate(t)
	srv, _ := server(t, http.StatusOK, `{"data":{"data":[]}}`)
	k := &fakeKeychain{entries: map[string]string{}, writeErr: cli.ErrKeychainUnavailable}
	args := []string{"login", "--token", "test-keychain-secret", "--api-base-url", srv.URL}
	_, notes, err := runKeychain(t, k, args...)
	require.NoError(t, err)
	require.Contains(t, notes, path)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(raw), "test-keychain-secret")
	require.NotContains(t, string(raw), "token_keychain")
	info, err := os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	k.writeErr = nil
	blocked := path + ".blocked"
	k.onSet = func() { require.NoError(t, os.Rename(path, blocked)); require.NoError(t, os.Mkdir(path, 0o700)) }
	_, _, err = runKeychain(t, k, args...)
	require.Error(t, err)
	require.Empty(t, k.entries)
	kept, err := os.ReadFile(blocked)
	require.NoError(t, err)
	require.Equal(t, raw, kept)
}

func TestKeychainRotationKeepsPreviousTokenOnSaveFailure(t *testing.T) {
	path := isolate(t)
	srv, _ := server(t, http.StatusOK, `{"data":{"data":[]}}`)
	k := &fakeKeychain{entries: map[string]string{}}
	_, _, err := runKeychain(t, k, "login", "--token", "old-token", "--api-base-url", srv.URL)
	require.NoError(t, err)
	k.onSet = func() {
		require.NoError(t, os.Rename(path, path+".old"))
		require.NoError(t, os.Mkdir(path, 0o700))
	}
	_, _, err = runKeychain(t, k, "login", "--token", "new-token", "--api-base-url", srv.URL)
	require.Error(t, err)
	require.Len(t, k.entries, 1)
	for _, token := range k.entries {
		require.Equal(t, "old-token", token)
	}
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Rename(path+".old", path))
	k.deleteErr = errFakeKeychain
	_, _, err = runKeychain(t, k, "logout")
	require.ErrorContains(t, err, "still in the keychain")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(raw), "token_keychain:")
}

func TestKeychainSetCancellationDoesNotFallBack(t *testing.T) {
	for _, cause := range []error{cli.ErrKeychainTimeout, cli.ErrKeychainInterrupted} {
		t.Run(cause.Error(), func(t *testing.T) {
			path := isolate(t)
			require.NoError(t, os.WriteFile(path, []byte("token: original\n"), 0o600))
			srv, _ := server(t, http.StatusOK, `{"data":{"data":[]}}`)
			k := &fakeKeychain{entries: map[string]string{}, writeErr: cause}
			_, _, err := runKeychain(t, k, "login", "--token", "test-keychain-secret", "--api-base-url", srv.URL)
			require.ErrorIs(t, err, cause)
			require.NotEqual(t, errmap.ExitOK, errmap.ExitCode(err))
			require.Equal(t, 1, k.deletes)
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, "token: original\n", string(raw))
		})
	}
}

func TestKeychainCopiedConfigAndReplacementWarning(t *testing.T) {
	for _, operation := range []string{"login", "config set"} {
		t.Run(operation, func(t *testing.T) {
			path := isolate(t)
			srv, _ := server(t, http.StatusOK, `{"data":{"data":[]}}`)
			k := &fakeKeychain{entries: map[string]string{}}
			_, _, err := runKeychain(t, k, "login", "--token", "old-token", "--api-base-url", srv.URL)
			require.NoError(t, err)
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			copyPath := filepath.Join(t.TempDir(), "copy.yaml")
			require.NoError(t, os.WriteFile(copyPath, raw, 0o600)) //nolint:gosec // Both paths are test-owned.
			_, _, err = runKeychain(t, k, "api", "GET", "/probe", "--config", copyPath)
			require.NoError(t, err)
			k.deleteErr = errFakeKeychain
			args := []string{"config", "set", "token", "new-token"}
			if operation == "login" {
				args = []string{"login", "--token", "new-token", "--api-base-url", srv.URL}
			}
			out, notes, err := runKeychain(t, k, args...)
			require.NoError(t, err)
			require.Contains(t, notes, "warning")
			require.NotEmpty(t, out+notes)
		})
	}
}

func TestKeychainReadOnceForClusterCreate(t *testing.T) {
	isolate(t)
	k := &fakeKeychain{entries: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"identifier":"cluster-id"}`)
	}))
	defer srv.Close()
	_, _, err := runKeychain(t, k, "login", "--token", "test-keychain-secret", "--api-base-url", srv.URL)
	require.NoError(t, err)
	_, _, err = runKeychain(t, k, "k8s", "cluster", "create", "--api-server-allowlist", "192.0.2.0/24", "--name", "demo", "--location", "0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	require.Equal(t, 1, k.reads)
}

func TestKeychainRemoveRetriesDelete(t *testing.T) {
	path := isolate(t)
	srv, _ := server(t, http.StatusOK, `{"data":{"data":[]}}`)
	k := &fakeKeychain{entries: map[string]string{}}
	_, _, err := runKeychain(t, k, "login", "--account", "work", "--token", "test-keychain-secret", "--api-base-url", srv.URL)
	require.NoError(t, err)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	k.deleteErr = errFakeKeychain
	_, _, err = runKeychain(t, k, "account", "remove", "work", "--yes")
	require.ErrorContains(t, err, "still in the keychain")
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
	k.deleteErr = cli.ErrKeychainMissing
	_, _, err = runKeychain(t, k, "account", "remove", "work", "--yes")
	require.NoError(t, err)
}

func TestKeychainCompletionNeverReadsStoredSecret(t *testing.T) {
	path := isolate(t)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "1" {
			_, _ = io.WriteString(w, `{"data":{"data":[{"identifier":"loc1","name":"Berlin","code":"ANX04"}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
	}))
	defer srv.Close()
	cfg := config.Config{ActiveAccount: "work", TokenKeychain: "default-marker", APIBaseURL: srv.URL, Accounts: map[string]config.Account{
		"work": {TokenKeychain: "work-marker", APIBaseURL: srv.URL}, "file": {Token: "file-token", APIBaseURL: srv.URL},
	}}
	require.NoError(t, config.Save(path, cfg))
	for _, tc := range []struct {
		name, env string
		args      []string
		remote    bool
	}{
		{"keychain only", "", nil, false},
		{"explicit token", "", []string{"--token", "flag-token"}, true},
		{"environment token", "env-token", nil, true},
		{"file token", "", []string{"--account", "file"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ANEXIA_TOKEN", tc.env)
			requests.Store(0)
			k := &fakeKeychain{entries: map[string]string{}}
			args := append([]string{"__complete", "location", "get"}, tc.args...)
			out, notes, err := runKeychain(t, k, append(args, "ber")...)
			require.NoError(t, err)
			require.Empty(t, notes)
			require.Zero(t, k.reads+k.writes+k.deletes)
			if tc.remote {
				require.Equal(t, "Berlin\tANX04\n:4\n", out)
				require.Positive(t, requests.Load())
			} else {
				require.Equal(t, ":4\n", out)
				require.Zero(t, requests.Load())
			}
		})
	}
	k := &fakeKeychain{entries: map[string]string{}}
	requests.Store(0)
	out, notes, err := runKeychain(t, k, "__complete", "location", "get", "--account", "wor")
	require.NoError(t, err)
	require.Equal(t, "work\n:4\n", out)
	require.Empty(t, notes)
	out, notes, err = runKeychain(t, k, "__complete", "location", "get", "--output", "j")
	require.NoError(t, err)
	require.Equal(t, "json\n:4\n", out)
	require.Empty(t, notes)
	require.Zero(t, k.reads+k.writes+k.deletes)
	require.Zero(t, requests.Load())
}

func TestKeychainDeleteTimeoutKeepsMarker(t *testing.T) {
	path := isolate(t)
	cfg := config.Config{TokenKeychain: "marker"}
	require.NoError(t, config.Save(path, cfg))
	k := &fakeKeychain{deleteErr: cli.ErrKeychainTimeout}
	_, _, err := runKeychain(t, k, "logout")
	require.ErrorContains(t, err, "could not confirm")
	require.ErrorContains(t, err, "again")
	stored, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, cfg, stored)
}
