package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keychainHelper  = "__anexia_keychain"
	keychainService = "anexia-cli"
	keychainTimeout = 5 * time.Second
)

// The backend has no context support. Use a short-lived helper so a locked
// keychain or stalled Secret Service cannot block the parent CLI indefinitely.
type systemKeychain struct{}

func (systemKeychain) Get(key string) (string, error) { return keychainCall("get", key, "") }
func (systemKeychain) Set(key, token string) error {
	_, err := keychainCall("set", key, token)
	return err
}

func (systemKeychain) Delete(key string) error {
	_, err := keychainCall("delete", key, "")
	return err
}

func keychainCall(operation, key, token string) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), keychainTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, keychainHelper, operation, key) //nolint:gosec // Fixed executable and internal operation; the token travels over stdin.
	cmd.Stdin = strings.NewReader(token)
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	if err != nil {
		return "", errors.New("keychain operation failed")
	}
	return string(data), nil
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
