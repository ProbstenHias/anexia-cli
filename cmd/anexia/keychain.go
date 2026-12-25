package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

const (
	keychainHelper         = "__anexia_keychain"
	keychainService        = "anexia-cli"
	keychainTimeout        = 60 * time.Second
	keychainNotice         = 3 * time.Second
	keychainCleanupTimeout = 2 * time.Second
)

// The backend has no context support. Use a short-lived helper so a locked
// keychain or stalled Secret Service cannot block the parent CLI indefinitely.
type systemKeychain struct{ notices io.Writer }

func (k systemKeychain) Get(key string) (string, error) {
	return k.call("get", key, "", keychainTimeout, keychainNotice)
}

func (k systemKeychain) Set(key, token string) error {
	_, err := k.call("set", key, token, keychainTimeout, keychainNotice)
	return err
}

func (k systemKeychain) Delete(key string) error {
	_, err := k.call("delete", key, "", keychainTimeout, keychainNotice)
	return err
}

func (k systemKeychain) Cleanup(key string) error {
	_, err := k.call("delete", key, "", keychainCleanupTimeout, 0)
	return err
}

func (k systemKeychain) call(operation, key, token string, timeout, notice time.Duration) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(executable, keychainHelper, operation, key) //nolint:gosec // Fixed executable and internal operation; the token travels over stdin.
	cmd.Stdin = strings.NewReader(token)
	return runKeychainProcess(cmd, k.notices, timeout, notice)
}

func runKeychainProcess(cmd *exec.Cmd, notices io.Writer, timeout, notice time.Duration) (string, error) {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	prepareKeychainProcess(cmd)
	cmd.WaitDelay = time.Second
	var output strings.Builder
	cmd.Stdout = &output
	if err := cmd.Start(); err != nil {
		return "", errors.New("could not start keychain helper")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	var waiting <-chan time.Time
	if notice > 0 && notices != nil {
		timer := time.NewTimer(notice)
		defer timer.Stop()
		waiting = timer.C
	}
	for {
		select {
		case <-waiting:
			_, _ = fmt.Fprintln(notices, "waiting for the system keychain")
			waiting = nil
		case <-interrupt:
			stopKeychainProcess(cmd.Process)
			<-done //nolint:errcheck // The interrupt takes precedence over the killed process exit status.
			return "", cli.ErrKeychainInterrupted
		case <-deadline.C:
			stopKeychainProcess(cmd.Process)
			<-done //nolint:errcheck // Timeout takes precedence over the killed process exit status.
			return "", cli.ErrKeychainTimeout
		case err := <-done:
			select {
			case <-interrupt:
				stopKeychainProcess(cmd.Process)
				return "", cli.ErrKeychainInterrupted
			default:
			}
			if err == nil {
				return output.String(), nil
			}
			if status, ok := errors.AsType[*exec.ExitError](err); ok && status.ExitCode() == keychainUnavailableExit {
				return "", cli.ErrKeychainUnavailable
			}
			return "", errors.New("keychain operation failed")
		}
	}
}

const keychainUnavailableExit = 2

func keychainUnavailable(err error) bool {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	if runtime.GOOS != "linux" {
		return false
	}
	if dbusErr, ok := errors.AsType[dbus.Error](err); ok {
		return dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" || dbusErr.Name == "org.freedesktop.DBus.Error.NameHasNoOwner"
	}
	if _, ok := errors.AsType[*net.OpError](err); ok {
		return true
	}
	return strings.Contains(err.Error(), "unable to determine session bus address") || strings.Contains(err.Error(), "dbus-launch")
}

func runKeychainHelper(operation, key string, in io.Reader, out io.Writer) error {
	switch operation {
	case "get":
		token, err := keyring.Get(keychainService, key)
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, token)
		return err
	case "set":
		data, err := io.ReadAll(in)
		if err != nil {
			return err
		}
		return keyring.Set(keychainService, key, string(data))
	case "delete":
		err := keyring.Delete(keychainService, key)
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	default:
		return errors.New("unknown keychain operation")
	}
}
