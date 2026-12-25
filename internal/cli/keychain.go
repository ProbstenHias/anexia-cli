package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

var (
	ErrKeychainInterrupted = errors.New("system keychain operation interrupted")
	ErrKeychainTimeout     = errors.New("timed out waiting for the system keychain")
	ErrKeychainUnavailable = errors.New("system keychain is unavailable")
	ErrKeychainMissing     = errors.New("keychain entry not found")
)

func keychainKey(account, marker string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(account+"\x00"+marker)))
}

func (g *globalOptions) readKeychain(account, marker string) (string, error) {
	key := keychainKey(account, marker)
	if token, ok := g.keychainTokens[key]; ok {
		return token, nil
	}
	if g.keychain != nil {
		token, err := g.keychain.Get(key)
		if err == nil && token != "" {
			if g.keychainTokens == nil {
				g.keychainTokens = make(map[string]string)
			}
			g.keychainTokens[key] = token
			return token, nil
		}
		for _, cause := range []error{ErrKeychainTimeout, ErrKeychainInterrupted} {
			if errors.Is(err, cause) {
				return "", fmt.Errorf("%w: %w", errmap.ErrAuth, cause)
			}
		}
	}
	return "", fmt.Errorf("%w: cannot read the keychain token for account %q; unlock the keychain or run 'anexia login --account %s' again if the entry is missing", errmap.ErrAuth, account, account)
}

func (g *globalOptions) deleteKeychain(account, marker string) error {
	if marker == "" {
		return nil
	}
	if g.keychain != nil {
		err := g.keychain.Delete(keychainKey(account, marker))
		if err == nil || errors.Is(err, ErrKeychainMissing) {
			return nil
		}
		for _, cause := range []error{ErrKeychainTimeout, ErrKeychainInterrupted} {
			if errors.Is(err, cause) {
				return fmt.Errorf("could not confirm deletion of the keychain token for account %q; run the command again: %w", account, cause)
			}
		}
	}
	return fmt.Errorf("could not delete the token for account %q; token is still in the keychain", account)
}

func (g *globalOptions) warnKeychainCleanup(account, marker string) {
	if err := g.deleteKeychain(account, marker); err != nil {
		_, _ = fmt.Fprintf(g.notices, "warning: previous token cleanup failed: %s\n", err)
	}
}

func (g *globalOptions) saveLogin(path, name string, cfg config.Config, a config.Account, token string) (string, error) {
	previous := a.TokenKeychain
	a.Token, a.TokenKeychain = token, ""
	where := fmt.Sprintf("config file %q (keychain unavailable)", path)
	if g.keychain != nil {
		// A fresh entry keeps the previous token and endpoint paired if saving fails.
		marker := rand.Text()
		key := keychainKey(name, marker)
		if err := g.keychain.Set(key, token); err == nil {
			a.Token, a.TokenKeychain = "", marker
			where = "the keychain"
		} else {
			_ = g.keychain.Cleanup(key)
			switch {
			case errors.Is(err, ErrKeychainUnavailable):
			case errors.Is(err, ErrKeychainTimeout):
				return "", ErrKeychainTimeout
			case errors.Is(err, ErrKeychainInterrupted):
				return "", ErrKeychainInterrupted
			default:
				return "", errors.New("could not save the token in the system keychain; previous config was not changed")
			}
		}
	}
	cfg.PutAccount(name, a)
	if err := config.Save(path, cfg); err != nil {
		if a.TokenKeychain != "" {
			_ = g.keychain.Cleanup(keychainKey(name, a.TokenKeychain))
		}
		return "", err
	}
	g.warnKeychainCleanup(name, previous)
	return where, nil
}
