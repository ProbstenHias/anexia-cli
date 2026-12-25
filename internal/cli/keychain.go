package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func keychainKey(path, account, marker string) (string, error) {
	path, err := config.Path(path)
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolving absolute config path: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(absolute+"\x00"+account+"\x00"+marker))), nil
}

func (g *globalOptions) readKeychain(account, marker string) (string, error) {
	key, err := keychainKey(g.configPath, account, marker)
	if err != nil {
		return "", err
	}
	if g.keychain != nil {
		if token, err := g.keychain.Get(key); err == nil && token != "" {
			return token, nil
		}
	}
	return "", fmt.Errorf("%w: cannot read the keychain token for account %q; unlock the keychain or run 'anexia login --account %s' again if the entry is missing or the config file moved", errmap.ErrAuth, account, account)
}

func (g *globalOptions) deleteKeychain(path, account, marker string) error {
	if marker == "" {
		return nil
	}
	key, err := keychainKey(path, account, marker)
	if err != nil {
		return err
	}
	if g.keychain == nil || g.keychain.Delete(key) != nil {
		return fmt.Errorf("could not delete the keychain token for account %q", account)
	}
	return nil
}

func (g *globalOptions) saveLogin(path, name string, cfg config.Config, a config.Account, token string) (string, error) {
	previous := a.TokenKeychain
	a.Token, a.TokenKeychain = token, ""
	where := fmt.Sprintf("config file %q (keychain unavailable)", path)
	if g.keychain != nil {
		// A fresh entry keeps the previous token and endpoint paired if saving fails.
		marker := rand.Text()
		key, err := keychainKey(path, name, marker)
		if err != nil {
			return "", err
		}
		if g.keychain.Set(key, token) == nil {
			a.Token, a.TokenKeychain = "", marker
			where = "the keychain"
		}
	}
	cfg.PutAccount(name, a)
	if err := config.Save(path, cfg); err != nil {
		return "", errors.Join(err, g.deleteKeychain(path, name, a.TokenKeychain))
	}
	if err := g.deleteKeychain(path, name, previous); err != nil {
		return where, err
	}
	return where, nil
}
