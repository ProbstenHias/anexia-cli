package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestRootWithNoArgsPrintsHelp(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t)
	require.NoError(t, err)
	require.Contains(t, stdout, "anexia")
	require.Contains(t, stdout, "location")
	require.Contains(t, stdout, "config")
	require.Contains(t, stdout, "version")
}

func TestRootHelpListsGlobalFlags(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t)
	require.NoError(t, err)
	require.Contains(t, stdout, "--no-headers")
	require.Contains(t, stdout, "--yes")
	require.Contains(t, stdout, "table, json, yaml, tsv")
}

func TestVersionCommand(t *testing.T) {
	isolate(t)

	stdout, _, err := run(t, "version")
	require.NoError(t, err)
	require.Contains(t, stdout, "anexia dev")
}

// TestUsageMistakesExitWithUsageCode pins the exit code for every way a user
// can get the invocation wrong, since scripts branch on it.
func TestUsageMistakesExitWithUsageCode(t *testing.T) {
	isolate(t)

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown command", []string{"bogus"}, `unknown command "bogus"`},
		{"unknown command in group", []string{"dns", "bogus"}, `unknown command "bogus"`},
		{"unknown flag", []string{"location", "list", "--bogus"}, "unknown flag: --bogus"},
		{"too many arguments", []string{"location", "get", "a", "b"}, "accepts 1 arg(s), received 2"},
		{"missing argument", []string{"location", "get"}, "accepts 1 arg(s), received 0"},
		{"argument to a group", []string{"config", "view", "extra"}, "unknown command"},
		{"invalid output format", []string{"location", "list", "-o", "xml"}, "invalid output format"},
		{"invalid page", []string{"location", "list", "--page", "0"}, "--page 0 must be"},
		{"argument to completion", []string{"completion", "bash", "extra"}, `unknown command "extra"`},
		{"unknown completion shell", []string{"completion", "bogus"}, `unknown command "bogus"`},
		{"unknown help topic", []string{"help", "bogus"}, `unknown command "bogus"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := run(t, tt.args...)

			require.ErrorContains(t, err, tt.want)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err), "%v must exit with the usage code", tt.args)
		})
	}
}

// TestCompletionCommandsKeepCobraFunctionality pins the behavior retained from
// Cobra's default command while using an owned command for error classification.
func TestCompletionCommandsKeepCobraFunctionality(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			stdout, _, err := run(t, "completion", shell, "--no-descriptions")

			require.NoError(t, err)
			require.NotEmpty(t, stdout)
		})
	}

	root := cli.NewRootCommand(cli.Deps{})
	for _, path := range [][]string{{"completion", "bash"}, {"help"}} {
		cmd, _, err := root.Find(path)
		require.NoError(t, err)
		require.NotNil(t, cmd.ValidArgsFunction, "%v must disable file completion", path)

		completions, directive := cmd.ValidArgsFunction(cmd, nil, "")
		require.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		if path[0] == "help" {
			require.Contains(t, completions, "help\tHelp about any command")
		}
	}
}

func TestCompletionHelpKeepsInstallationGuidance(t *testing.T) {
	stdout, _, err := run(t, "completion", "bash", "--help")

	require.NoError(t, err)
	require.Contains(t, stdout, "bash-completion")
	require.Contains(t, stdout, "source <(anexia completion bash)")
}

// TestNonPositiveTimeoutIsAUsageMistake covers the user who passes a timeout
// that cannot succeed. Every request under a zero or negative deadline fails
// immediately, so reporting it as a timeout and advising the user to raise the
// value they just chose explains nothing. It is a bad flag value, like --page 0,
// and the Engine should never be contacted.
func TestNonPositiveTimeoutIsAUsageMistake(t *testing.T) {
	for _, timeout := range []string{"0", "-1s"} {
		t.Run(timeout, func(t *testing.T) {
			isolate(t)
			srv, last := server(t, http.StatusOK, twoLocations)

			_, _, err := run(t, "location", "list",
				"--timeout", timeout, "--token", "tok", "--api-base-url", srv.URL)

			require.Error(t, err)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.Contains(t, err.Error(), "--timeout")
			require.Empty(t, last.path, "no request should be made under an impossible deadline")
		})
	}
}

func TestConfirmationWithoutInputTellsTheUserAboutYes(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{}`)

	// No input at all, which is what a closed or empty stdin looks like.
	_, _, err := runWithInput(t, "", "tag", "delete", "t-1",
		"--service", "s-1", "--token", "tok", "--api-base-url", srv.URL)

	require.Error(t, err)
	require.Equal(t, errmap.ExitCanceled, errmap.ExitCode(err))
	require.Contains(t, err.Error(), "--yes")
	require.Empty(t, last.path, "a canceled delete must not reach the Engine")
}

func TestMissingTokenExitsWithAuthCode(t *testing.T) {
	isolate(t)

	_, _, err := run(t, "location", "list")

	require.ErrorContains(t, err, "not authenticated")
	require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
}

// TestEngineFailuresExitWithTheDocumentedCode walks the real command tree so
// the exit-code contract is checked end to end, on both clients. The generic
// and legacy commands must agree: the client a command happens to use is an
// implementation detail, not something a script should have to know.
func TestEngineFailuresExitWithTheDocumentedCode(t *testing.T) {
	commands := map[string][]string{
		"generic": {"resource", "get", "id-1"},
		"legacy":  {"tag", "get", "t-1"},
	}

	statuses := []struct {
		name   string
		status int
		want   int
	}{
		{"unauthorized", http.StatusUnauthorized, errmap.ExitAuth},
		{"forbidden", http.StatusForbidden, errmap.ExitAuth},
		{"not found", http.StatusNotFound, errmap.ExitNotFound},
		{"too many requests", http.StatusTooManyRequests, errmap.ExitRateLimited},
		{"server error", http.StatusInternalServerError, errmap.ExitError},
	}

	// The Engine does not always repeat its status in the response body, and
	// the exit code must not depend on whether it does. A bodyless response is
	// ordinary for a failed DELETE, and a proxy or WAF in front of the Engine
	// answers with HTML rather than JSON, so neither shape may change the
	// classification either.
	bodies := map[string]func(int) string{
		"body echoes the status": func(status int) string {
			return `{"error":{"code":` + strconv.Itoa(status) + `,"message":"nope"}}`
		},
		"body omits the status": func(int) string {
			return `{"error":{"message":"nope"}}`
		},
		"body is empty": func(int) string {
			return ""
		},
		"body is not json": func(int) string {
			return `<html><body>Forbidden</body></html>`
		},
	}

	for client, args := range commands {
		for body, render := range bodies {
			for _, tt := range statuses {
				t.Run(client+" "+body+" "+tt.name, func(t *testing.T) {
					isolate(t)
					srv, _ := server(t, tt.status, render(tt.status))

					_, _, err := run(t, append(args, "--token", "tok", "--api-base-url", srv.URL)...)

					require.Error(t, err)
					require.Equal(t, tt.want, errmap.ExitCode(err))
				})
			}
		}
	}
}

// TestTimeoutExitsWithTimeoutCode pins exit code 5 on both clients.
func TestTimeoutExitsWithTimeoutCode(t *testing.T) {
	commands := map[string][]string{
		"generic": {"resource", "list"},
		"legacy":  {"tag", "list"},
	}

	for client, args := range commands {
		t.Run(client, func(t *testing.T) {
			isolate(t)

			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			}))
			t.Cleanup(srv.Close)

			_, _, err := run(t, append(args,
				"--timeout", "20ms", "--token", "tok", "--api-base-url", srv.URL)...)

			require.Error(t, err)
			require.Equal(t, errmap.ExitTimeout, errmap.ExitCode(err))
			require.Contains(t, errmap.Message(err), "raise it with --timeout")
		})
	}
}

// TestDeclinedConfirmationExitsWithCanceledCode pins exit code 7.
func TestDeclinedConfirmationExitsWithCanceledCode(t *testing.T) {
	isolate(t)
	srv, last := server(t, http.StatusOK, `{}`)

	_, stderrText, err := runWithInput(t, "n\n", "tag", "delete", "t-1",
		"--service", "s-1", "--token", "tok", "--api-base-url", srv.URL)

	require.Error(t, err)
	require.Equal(t, errmap.ExitCanceled, errmap.ExitCode(err))
	require.Contains(t, stderrText, `delete tag "t-1"`)
	require.Empty(t, last.path, "a declined confirmation must not reach the Engine")
}

// TestEngineFailureMessagesAreReadable pins that the legacy client's struct
// dump never reaches the user.
func TestEngineFailureMessagesAreReadable(t *testing.T) {
	isolate(t)
	srv, _ := server(t, http.StatusNotFound, `{"error":{"code":404,"message":"tag not found"}}`)

	_, _, err := run(t, "tag", "get", "t-1", "--token", "tok", "--api-base-url", srv.URL)

	require.Error(t, err)
	require.Contains(t, errmap.Message(err), `reading tag "t-1"`)
	require.Contains(t, errmap.Message(err), "tag not found (404)")
	require.NotContains(t, errmap.Message(err), "received error from api")
}

// TestNounsAcceptTheirPlural pins the documented alias on every noun, whether
// it is registry-driven or hand-written.
// TestDeleteAcceptsDestroy pins the one documented verb alias. The design doc
// promises it, and without a test the alias can be dropped without notice.
func TestDeleteAcceptsDestroy(t *testing.T) {
	isolate(t)

	srv, last := server(t, http.StatusNoContent, "")

	_, stderr, err := run(t, "tag", "destroy", "t-1", "--service", "s-1", "--yes",
		"--token", "tok", "--api-base-url", srv.URL)

	require.NoError(t, err)
	require.Equal(t, http.MethodDelete, last.method)
	require.Equal(t, "deleted tag t-1\n", stderr)
}

func TestConfigPath(t *testing.T) {
	path := isolate(t)

	stdout, _, err := run(t, "config", "path")
	require.NoError(t, err)
	require.Equal(t, path+"\n", stdout)
}

func TestConfigInitCreatesFile(t *testing.T) {
	path := isolate(t)

	stdout, _, err := run(t, "config", "init")
	require.NoError(t, err)
	require.Contains(t, stdout, path)

	fi, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestConfigInitRefusesExistingFile(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path, []byte("token: t\n"), 0o600))

	_, _, err := run(t, "config", "init")
	require.ErrorContains(t, err, "already exists")

	body, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "token: t\n", string(body), "existing config must be untouched")
}

func TestConfigInitForceOverwrites(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path, []byte("token: t\n"), 0o600))

	_, _, err := run(t, "config", "init", "--force")
	require.NoError(t, err)

	body, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "{}\n", string(body))
}

func TestConfigSetThenGet(t *testing.T) {
	path := isolate(t)

	_, _, err := run(t, "config", "set", "token", "abcdefghij")
	require.NoError(t, err)

	_, _, err = run(t, "config", "set", "api_base_url", "https://engine.example.com")
	require.NoError(t, err)

	fi, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	stdout, _, err := run(t, "config", "get", "token")
	require.NoError(t, err)
	require.Equal(t, "******ghij\n", stdout, "token must be masked")

	stdout, _, err = run(t, "config", "get", "api_base_url")
	require.NoError(t, err)
	require.Equal(t, "https://engine.example.com\n", stdout)
}

func TestConfigSetPreservesOtherKeys(t *testing.T) {
	isolate(t)

	_, _, err := run(t, "config", "set", "token", "abcdefghij")
	require.NoError(t, err)
	_, _, err = run(t, "config", "set", "api_base_url", "https://engine.example.com")
	require.NoError(t, err)

	stdout, _, err := run(t, "config", "get", "token")
	require.NoError(t, err)
	require.Equal(t, "******ghij\n", stdout)
}

func TestConfigSetUnknownKey(t *testing.T) {
	isolate(t)

	_, _, err := run(t, "config", "set", "nope", "x")
	require.ErrorContains(t, err, `unknown config key "nope"`)
	require.ErrorContains(t, err, "token, api_base_url")
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
}

func TestConfigGetUnknownKey(t *testing.T) {
	isolate(t)

	_, _, err := run(t, "config", "get", "nope")
	require.ErrorContains(t, err, `unknown config key "nope"`)
	require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
}

// TestExplicitInvalidAPIBaseURLIsAUsageMistake covers malformed values passed
// directly as flags on both client paths. A bad stored value remains a config
// error, but an invalid explicit flag is an invocation mistake.
func TestExplicitInvalidAPIBaseURLIsAUsageMistake(t *testing.T) {
	tests := [][]string{
		{"location", "list"},
		{"service", "list"},
	}

	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolate(t)

			_, _, err := run(t, append(slices.Clone(args),
				"--token", "tok", "--api-base-url", "not-a-url")...)

			require.Error(t, err)
			require.Equal(t, errmap.ExitUsage, errmap.ExitCode(err))
			require.ErrorContains(t, err, "api-base-url")
		})
	}
}

func TestConfigViewTableMasksToken(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path,
		[]byte("token: abcdefghij\napi_base_url: https://engine.example.com\n"), 0o600))

	stdout, _, err := run(t, "config", "view")
	require.NoError(t, err)
	require.NotContains(t, stdout, "abcdefghij")
	require.Contains(t, stdout, "******ghij")
	require.Contains(t, stdout, "https://engine.example.com")
}

func TestConfigViewJSONMasksToken(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path,
		[]byte("token: abcdefghij\napi_base_url: https://engine.example.com\n"), 0o600))

	stdout, _, err := run(t, "config", "view", "-o", "json")
	require.NoError(t, err)

	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	require.Equal(t, "******ghij", got["token"])
	require.Equal(t, "https://engine.example.com", got["api_base_url"])
}

// TestConfigViewYAMLMasksToken pins the structured YAML branch end to end.
// JSON has its own test, but a regression routing YAML through the table branch
// would otherwise leave the suite green.
func TestConfigViewYAMLMasksToken(t *testing.T) {
	path := isolate(t)
	require.NoError(t, os.WriteFile(path,
		[]byte("token: abcdefghij\napi_base_url: https://engine.example.com\n"), 0o600))

	stdout, stderr, err := run(t, "config", "view", "-o", "yaml")
	require.NoError(t, err)
	require.Empty(t, stderr)
	require.Equal(t, "api_base_url: https://engine.example.com\ntoken: '******ghij'\n", stdout)
	require.NotContains(t, stdout, "abcdefghij")
}

func TestConfigCommandsNeedNoToken(t *testing.T) {
	isolate(t)

	for _, args := range [][]string{{"config", "path"}, {"config", "view"}} {
		_, _, err := run(t, args...)
		require.NoError(t, err, args)
	}
}
