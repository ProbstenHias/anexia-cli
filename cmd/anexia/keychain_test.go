package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

func TestKeychainHelperWait(t *testing.T) {
	if os.Getenv("ANEXIA_FAKE_KEYCHAIN_HELPER") == "1" {
		time.Sleep(5 * time.Second)
		return
	}
	var notes bytes.Buffer
	executable, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(executable, "-test.run=^TestKeychainHelperWait$") //nolint:gosec // Runs the test binary, not the system keychain.
	cmd.Env = append(os.Environ(), "ANEXIA_FAKE_KEYCHAIN_HELPER=1")
	_, err = runKeychainProcess(cmd, &notes, 100*time.Millisecond, 10*time.Millisecond)
	require.ErrorIs(t, err, cli.ErrKeychainTimeout)
	require.Equal(t, "waiting for the system keychain\n", notes.String())
}

func TestKeychainTimeoutStopsChildProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix shell")
	}
	// The child inherits stdout. If only the parent is killed, WaitDelay has
	// to close the pipe itself after one second.
	cmd := exec.Command("sh", "-c", "sleep 10 & wait")
	start := time.Now()
	_, err := runKeychainProcess(cmd, io.Discard, 100*time.Millisecond, 0)
	require.ErrorIs(t, err, cli.ErrKeychainTimeout)
	require.Less(t, time.Since(start), time.Second)
}
