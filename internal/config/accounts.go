package config

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/pflag"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

const DefaultAccount = "default"

var accountName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

type Account struct {
	TokenKeychain string `json:"-" yaml:"token_keychain,omitempty"`
	Location      string `json:"location,omitempty" yaml:"location,omitempty"`
	Token         string `json:"token" yaml:"token,omitempty"`
	APIBaseURL    string `json:"api_base_url" yaml:"api_base_url,omitempty"`
}

func (a Account) TokenDisplay() string {
	if a.TokenKeychain != "" {
		return "keychain"
	}
	return Mask(a.Token)
}

func ValidateAccountName(name string) error {
	if !accountName.MatchString(name) {
		return fmt.Errorf("invalid account name %q: use letters, digits, underscores or hyphens, starting with a letter or digit", name)
	}
	return nil
}

func (c Config) ActiveName() string {
	if c.ActiveAccount == "" {
		return DefaultAccount
	}
	return c.ActiveAccount
}

func (c Config) AccountNames() []string {
	names := slices.AppendSeq([]string{DefaultAccount}, maps.Keys(c.Accounts))
	slices.Sort(names)
	return names
}

func (c Config) Account(name string) (Account, error) {
	if name == DefaultAccount {
		return Account{Token: c.Token, TokenKeychain: c.TokenKeychain, APIBaseURL: c.APIBaseURL, Location: c.Location}, nil
	}
	if a, ok := c.Accounts[name]; ok {
		return a, nil
	}
	return Account{}, errmap.Usagef("unknown account %q; known accounts: %s", name, strings.Join(c.AccountNames(), ", "))
}

// StoredAccount selects an explicit saved account or validates the active one.
func (c Config) StoredAccount(selected *string) (string, Account, error) {
	if selected != nil {
		a, err := c.Account(*selected)
		return *selected, a, err
	}
	name := c.ActiveName()
	a, err := c.Account(name)
	if err != nil {
		return "", Account{}, fmt.Errorf("active_account is not saved; run 'anexia account use <name>' to fix it: %w", err)
	}
	return name, a, nil
}

func (c *Config) PutAccount(name string, a Account) {
	if name == DefaultAccount {
		c.Token, c.TokenKeychain, c.APIBaseURL, c.Location = a.Token, a.TokenKeychain, a.APIBaseURL, a.Location
		return
	}
	if c.Accounts == nil {
		c.Accounts = make(map[string]Account)
	}
	c.Accounts[name] = a
}

func (c *Config) UseAccount(name string) error {
	if _, err := c.Account(name); err != nil {
		return err
	}
	c.ActiveAccount = name
	return nil
}

// RemoveAccount clears the reserved default slot or drops a named account.
func (c *Config) RemoveAccount(name string) {
	if name == DefaultAccount {
		c.Token, c.TokenKeychain, c.APIBaseURL, c.Location = "", "", "", ""
	}
	delete(c.Accounts, name)
	if name == c.ActiveName() {
		c.ActiveAccount = ""
	}
}

// Resolve selects the account for Engine requests, including its location,
// and applies explicit credential and endpoint overrides.
func Resolve(path string, flags *pflag.FlagSet, environ func() []string) (Config, error) {
	if flags != nil && flags.Changed("token") && flags.Changed("account") {
		return Config{}, errmap.Usagef("--token and --account cannot be used together except with login")
	}
	cfg, err := Load(path)
	if err != nil {
		return Config{}, err
	}
	if environ == nil {
		environ = os.Environ
	}
	env := make(map[string]string)
	for _, entry := range environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			env[key] = value
		}
	}
	var selected *string
	var token string
	switch {
	case flags != nil && flags.Changed("token"):
		selected, token = new(DefaultAccount), flags.Lookup("token").Value.String()
	case flags != nil && flags.Changed("account"):
		selected = new(flags.Lookup("account").Value.String())
	case env["ANEXIA_TOKEN"] != "":
		selected, token = new(DefaultAccount), env["ANEXIA_TOKEN"]
	case env["ANEXIA_ACCOUNT"] != "":
		selected = new(env["ANEXIA_ACCOUNT"])
	}
	name, a, err := cfg.StoredAccount(selected)
	if err != nil {
		return Config{}, err
	}
	if token != "" || (flags != nil && flags.Changed("token")) {
		a.Token, a.TokenKeychain = token, ""
	}
	var keychainAccount string
	if a.TokenKeychain != "" {
		keychainAccount = name
	}
	return Config{Token: a.Token, TokenKeychain: a.TokenKeychain, KeychainAccount: keychainAccount, Location: a.Location, APIBaseURL: OverrideBaseURL(a.APIBaseURL, env["ANEXIA_API_BASE_URL"], flags)}, nil
}

// OverrideBaseURL takes the first endpoint set by flag, environment or file.
func OverrideBaseURL(saved, env string, flags *pflag.FlagSet) string {
	if flags != nil && flags.Changed("api-base-url") {
		return flags.Lookup("api-base-url").Value.String()
	}
	if env != "" {
		return env
	}
	return saved
}

// LoginAccount selects the target for verified credentials without borrowing
// an endpoint from another saved account.
func (c Config) LoginAccount(selected *string) (string, Account, error) {
	if selected == nil {
		return c.StoredAccount(nil)
	}
	name := *selected
	if err := ValidateAccountName(name); err != nil {
		return "", Account{}, errmap.Usage(err)
	}
	if name == DefaultAccount {
		return name, Account{Token: c.Token, TokenKeychain: c.TokenKeychain, APIBaseURL: c.APIBaseURL, Location: c.Location}, nil
	}
	return name, c.Accounts[name], nil
}
