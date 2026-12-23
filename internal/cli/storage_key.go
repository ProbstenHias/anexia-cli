package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type storageKey struct {
	storage.Key
	Description string `json:"description,omitempty"`
}

func storageKeyObject(id string) *storageKey {
	return &storageKey{Key: storage.Key{Identifier: id}}
}

func storageKeyIdentity(k *storageKey) command.Identity {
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
	columns := []resource.Column[storageKey]{
		{Name: "name", Value: func(k *storageKey) string { return k.Name }},
		{Name: "identifier", Value: func(k *storageKey) string { return k.Identifier }},
	}
	createColumns := append(append([]resource.Column[storageKey]{}, columns...), resource.Column[storageKey]{Name: "secret URL", Value: func(k *storageKey) string { return k.SecretURL }})
	noun.AddCommand(storageKeyCreate(opts, createColumns), storageKeyUpdate(opts, columns), storageRemove(opts, "key", storageKeyObject, storageKeyIdentity))
	return noun
}

func storageKeyCreate(opts *globalOptions, columns []resource.Column[storageKey]) *cobra.Command {
	var input storageKey
	var backend, tenant, user, expires, description string
	create := command.Create(opts, "key", columns, func(ctx context.Context, cmd *cobra.Command) (storageKey, error) {
		if err := storageTextFlags(cmd, "name", "backend", "tenant", "user"); err != nil {
			return storageKey{}, err
		}
		k := input
		var err error
		if cmd.Flags().Changed("expires") {
			k.ExpireDate, err = storageKeyExpiry(expires, time.Now())
			if err != nil {
				return storageKey{}, err
			}
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageKey{}, err
		}
		b, t, err := storageReferences(ctx, cmd, a, backend, tenant)
		if err != nil {
			return storageKey{}, err
		}
		u, err := storageID(ctx, cmd, a, "user", user, storageUserObject(""), storageUserIdentity)
		if err != nil {
			return storageKey{}, err
		}
		body := map[string]any{"name": k.Name, "backend": b.Identifier, "tenant": t.Identifier, "user": u}
		if k.ExpireDate != nil {
			body["expiry_date"] = k.ExpireDate
		}
		if cmd.Flags().Changed("description") {
			body["description"] = description
		}
		result := struct {
			*storageKey
			Secret string `json:"secret"`
		}{storageKey: &k}
		if err := a.Create(ctx, &storageWrite{IdentifiedObject: &k, body: body, result: &result}); err != nil {
			return storageKey{}, err
		}
		if result.Secret != "" {
			k.SecretURL = result.Secret
		}
		if k.SecretURL != "" {
			// A failed notice must not hide the created key.
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Store the secret URL now. This CLI only displays it on create.")
		}
		return k, nil
	})
	flags := create.Flags()
	flags.StringVar(&input.Name, "name", "", "key name")
	flags.StringVar(&backend, "backend", "", "backend name or identifier")
	flags.StringVar(&tenant, "tenant", "", "tenant name or identifier")
	flags.StringVar(&user, "user", "", "user name or identifier")
	flags.StringVar(&expires, "expires", "", "expiry as a Go duration or UTC date (YYYY-MM-DD)")
	flags.StringVar(&description, "description", "", "key description")
	command.Required(create, "name", "backend", "tenant", "user")
	return create
}

func storageKeyUpdate(opts *globalOptions, columns []resource.Column[storageKey]) *cobra.Command {
	var description string
	update := command.Update(opts, "key", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storageKey, error) {
		if err := command.RequireChanges(cmd, "description"); err != nil {
			return storageKey{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageKey{}, err
		}
		id, err := storageID(ctx, cmd, a, "key", input, storageKeyObject(""), storageKeyIdentity)
		if err != nil {
			return storageKey{}, err
		}
		k := storageKeyObject(id)
		err = a.Update(ctx, &storageWrite{IdentifiedObject: k, body: map[string]any{"description": description}, result: k})
		k.SecretURL = ""
		return *k, err
	})
	update.Flags().StringVar(&description, "description", "", "key description")
	return update
}
