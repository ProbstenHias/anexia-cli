package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func storageKeyObject(id string) *storage.Key { return &storage.Key{Identifier: id} }
func storageKeyIdentity(k *storage.Key) command.Identity {
	k.SecretURL = ""
	return command.Identity{ID: k.Identifier, Name: k.Name}
}

func storageKeyExpiry(value string, now time.Time) (*time.Time, error) {
	expiry, err := time.Parse(time.DateOnly, value)
	if err != nil {
		duration, err := time.ParseDuration(value)
		if err != nil {
			return nil, errmap.Usagef("--expires must be a duration such as 720h or a date such as 2027-01-31")
		}
		expiry = now.Add(duration)
	}
	expiry = expiry.UTC().Truncate(time.Second)
	if !expiry.After(now) {
		return nil, errmap.Usagef("--expires must be in the future")
	}
	return &expiry, nil
}

func newStorageKey(opts *globalOptions) *cobra.Command {
	noun := storageRead(opts, "key", "keys", storageKeyObject, storageKeyIdentity)
	columns := []resource.Column[storage.Key]{
		{Name: "name", Value: func(k *storage.Key) string { return k.Name }},
		{Name: "identifier", Value: func(k *storage.Key) string { return k.Identifier }},
	}
	createColumns := append(append([]resource.Column[storage.Key]{}, columns...), resource.Column[storage.Key]{Name: "secret URL", Value: func(k *storage.Key) string { return k.SecretURL }})
	noun.AddCommand(storageKeyCreate(opts, createColumns), storageKeyUpdate(opts, columns), storageRemove(opts, "key", storageKeyObject, storageKeyIdentity))
	return noun
}

func storageKeyCreate(opts *globalOptions, columns []resource.Column[storage.Key]) *cobra.Command {
	var input storage.Key
	var backend, tenant, user, expires string
	create := command.Create(opts, "key", columns, func(ctx context.Context, cmd *cobra.Command) (storage.Key, error) {
		if err := storageTextFlags(cmd, "name", "backend", "tenant", "user", "customer", "reseller"); err != nil {
			return storage.Key{}, err
		}
		if cmd.Flags().Changed("share") && !input.Share {
			return storage.Key{}, errmap.Usagef("omit --share to use the default; the API client cannot send --share=false")
		}
		k := input
		var err error
		if cmd.Flags().Changed("expires") {
			k.ExpireDate, err = storageKeyExpiry(expires, time.Now())
			if err != nil {
				return storage.Key{}, err
			}
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Key{}, err
		}
		b, t, err := storageReferences(ctx, cmd, a, backend, tenant)
		if err != nil {
			return storage.Key{}, err
		}
		u, err := storageID(ctx, cmd, a, "user", user, storageUserObject(""), storageUserIdentity)
		if err != nil {
			return storage.Key{}, err
		}
		k.Backend, k.Tenant, k.User = &b, &t, &common.PartialResource{Identifier: u}
		if err := a.Create(ctx, &k); err != nil {
			return storage.Key{}, err
		}
		if k.SecretURL != "" {
			if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "Store the secret URL now. This CLI only displays it on create."); err != nil {
				return storage.Key{}, err
			}
		}
		return k, nil
	})
	flags := create.Flags()
	flags.StringVar(&input.Name, "name", "", "key name")
	flags.StringVar(&backend, "backend", "", "backend name or identifier")
	flags.StringVar(&tenant, "tenant", "", "tenant name or identifier")
	flags.StringVar(&user, "user", "", "user name or identifier")
	flags.StringVar(&expires, "expires", "", "expiry as a Go duration or UTC date (YYYY-MM-DD)")
	flags.StringVar(&input.CustomerIdentifier, "customer", "", "customer identifier")
	flags.StringVar(&input.ResellerIdentifier, "reseller", "", "reseller identifier")
	flags.BoolVar(&input.Share, "share", false, "share the key")
	command.Required(create, "name", "backend", "tenant", "user")
	return create
}

func storageKeyUpdate(opts *globalOptions, columns []resource.Column[storage.Key]) *cobra.Command {
	var name, expires string
	update := command.Update(opts, "key", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storage.Key, error) {
		if err := command.RequireChanges(cmd, "name", "expires"); err != nil {
			return storage.Key{}, err
		}
		if err := storageTextFlags(cmd, "name"); err != nil {
			return storage.Key{}, err
		}
		k := storage.Key{Name: name}
		var err error
		if cmd.Flags().Changed("expires") {
			k.ExpireDate, err = storageKeyExpiry(expires, time.Now())
			if err != nil {
				return storage.Key{}, err
			}
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Key{}, err
		}
		k.Identifier, err = storageID(ctx, cmd, a, "key", input, storageKeyObject(""), storageKeyIdentity)
		if err != nil {
			return storage.Key{}, err
		}
		err = a.Update(ctx, &k)
		k.SecretURL = ""
		return k, err
	})
	update.Flags().StringVar(&name, "name", "", "new key name")
	update.Flags().StringVar(&expires, "expires", "", "expiry as a Go duration or UTC date (YYYY-MM-DD)")
	return update
}
