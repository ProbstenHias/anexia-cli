//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

type interruptOnKeychainNotice struct{}

func (interruptOnKeychainNotice) Write(data []byte) (int, error) {
	return len(data), syscall.Kill(os.Getpid(), syscall.SIGINT)
}

func TestKeychainInterruptStopsProcessTree(t *testing.T) {
	// The child inherits stdout, so killing only the shell would keep its pipe
	// open until WaitDelay. Wait also reaps the shell before returning.
	cmd := exec.Command("sh", "-c", "sleep 10 & wait")
	start := time.Now()
	_, err := runKeychainProcess(cmd, interruptOnKeychainNotice{}, 4*time.Second, 100*time.Millisecond)
	require.ErrorIs(t, err, cli.ErrKeychainInterrupted)
	require.NotNil(t, cmd.ProcessState)
	require.Less(t, time.Since(start), time.Second)
}
