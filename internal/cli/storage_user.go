package cli

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"

	"go.anx.io/go-anxcloud/pkg/apis/common"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func storageUserObject(id string) *storage.User { return &storage.User{Identifier: id} }
func storageUserIdentity(u *storage.User) command.Identity {
	return command.Identity{ID: u.Identifier, Name: u.UserName}
}

func storageID[T any](ctx context.Context, cmd *cobra.Command, a api.API, noun, input string, filter types.FilterObject, identity func(*T) command.Identity) (string, error) {
	id, err := storageResolve(ctx, cmd, a, noun, input, filter, identity)
	if err != nil {
		return "", err
	}
	if _, err := command.PathID(noun, id); err != nil {
		return "", err
	}
	return id, nil
}

func storageRemove[T any, P storageObject[T]](opts *globalOptions, noun string, object func(string) P, identity func(*T) command.Identity) *cobra.Command {
	return command.Delete(opts, noun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return command.Identity{}, err
		}
		id, err := storageID(ctx, cmd, a, noun, input, object(""), identity)
		if err != nil {
			return command.Identity{}, err
		}
		item := object(id)
		if err := a.Get(ctx, item); err != nil {
			return command.Identity{}, err
		}
		result := identity(item)
		result.ID = id
		return result, nil
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		return a.Destroy(ctx, object(id))
	})
}

func storageReferences(ctx context.Context, cmd *cobra.Command, a api.API, backend, tenant string) (backendRef, tenantRef common.PartialResource, err error) {
	b, err := storageID(ctx, cmd, a, "backend", backend, &storage.S3Backend{}, func(b *storage.S3Backend) command.Identity { return command.Identity{ID: b.Identifier, Name: b.Name} })
	if err != nil {
		return common.PartialResource{}, common.PartialResource{}, err
	}
	t, err := resolveStorageTenant(ctx, cmd, a, tenant)
	return common.PartialResource{Identifier: b}, common.PartialResource{Identifier: t}, err
}

func storageTextFlags(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		if !cmd.Flags().Changed(name) {
			continue
		}
		v, err := cmd.Flags().GetString(name)
		if err != nil {
			return err
		}
		if strings.TrimSpace(v) == "" {
			return errmap.Usagef("--%s must not be empty", name)
		}
	}
	return nil
}

func newStorageUser(opts *globalOptions) *cobra.Command {
	noun := storageRead(opts, "user", "users", storageUserObject, storageUserIdentity)
	columns := []resource.Column[storage.User]{
		{Name: "name", Value: func(u *storage.User) string { return u.UserName }},
		{Name: "full name", Value: func(u *storage.User) string { return u.FullName }},
		{Name: "identifier", Value: func(u *storage.User) string { return u.Identifier }},
	}
	var createUser storage.User
	var createEnabled bool
	var backend, tenant string
	create := command.Create(opts, "user", columns, func(ctx context.Context, cmd *cobra.Command) (storage.User, error) {
		if err := storageTextFlags(cmd, "name", "full-name", "backend", "tenant", "customer", "reseller"); err != nil {
			return storage.User{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.User{}, err
		}
		u := createUser
		u.Backend, u.Tenant, err = storageReferences(ctx, cmd, a, backend, tenant)
		if err != nil {
			return storage.User{}, err
		}
		if cmd.Flags().Changed("enabled") {
			u.Enabled = &createEnabled
		}
		err = a.Create(ctx, &u)
		return u, err
	})
	create.Flags().StringVar(&createUser.UserName, "name", "", "username")
	create.Flags().StringVar(&createUser.FullName, "full-name", "", "full name")
	create.Flags().BoolVar(&createEnabled, "enabled", false, "enable the user")
	create.Flags().StringVar(&backend, "backend", "", "backend name or identifier")
	create.Flags().StringVar(&tenant, "tenant", "", "tenant name or identifier")
	create.Flags().StringVar(&createUser.CustomerIdentifier, "customer", "", "customer identifier")
	create.Flags().StringVar(&createUser.ResellerIdentifier, "reseller", "", "reseller identifier")
	create.Flags().BoolVar(&createUser.Share, "share", false, "share the user")
	command.Required(create, "name", "full-name", "backend", "tenant")
	var patch storage.User
	var updateEnabled bool
	update := command.Update(opts, "user", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storage.User, error) {
		if err := command.RequireChanges(cmd, "name", "full-name", "enabled"); err != nil {
			return storage.User{}, err
		}
		if err := storageTextFlags(cmd, "name", "full-name"); err != nil {
			return storage.User{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.User{}, err
		}
		u := patch
		u.Identifier, err = storageID(ctx, cmd, a, "user", input, storageUserObject(""), storageUserIdentity)
		if err != nil {
			return storage.User{}, err
		}
		if cmd.Flags().Changed("enabled") {
			u.Enabled = &updateEnabled
		}
		err = a.Update(ctx, &u)
		return u, err
	})
	update.Flags().StringVar(&patch.UserName, "name", "", "new username")
	update.Flags().StringVar(&patch.FullName, "full-name", "", "new full name")
	update.Flags().BoolVar(&updateEnabled, "enabled", false, "set whether the user is enabled")
	noun.AddCommand(create, update, storageRemove(opts, "user", storageUserObject, storageUserIdentity))
	return noun
}
