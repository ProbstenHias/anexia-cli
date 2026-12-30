package cli

import (
	"context"
	"math"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"

	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func tenantIdentity(t *storage.Tenant) command.Identity {
	return command.Identity{ID: t.Identifier, Name: t.Name}
}

func newStorageTenant(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[storage.Tenant]{
		{Name: "name", Value: func(t *storage.Tenant) string { return t.Name }},
		{Name: "description", Value: func(t *storage.Tenant) string { return t.Description }},
		{Name: "identifier", Value: func(t *storage.Tenant) string { return t.Identifier }},
	}
	list := command.List(opts, "tenants", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]storage.Tenant, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[storage.Tenant](a, &storage.Tenant{}))
		for i := range items {
			items[i].Password = ""
		}
		return items, err
	})
	get := func(ctx context.Context, cmd *cobra.Command, input string) (storage.Tenant, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Tenant{}, err
		}
		id, err := resolveStorageTenant(ctx, cmd, a, input)
		if err != nil {
			return storage.Tenant{}, err
		}
		t := storage.Tenant{Identifier: id}
		err = a.Get(ctx, &t)
		t.Password = ""
		return t, err
	}
	remove := command.Delete(opts, "tenant", false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		t, err := get(ctx, cmd, input)
		if err != nil {
			return command.Identity{}, err
		}
		if _, err := command.PathID("tenant", t.Identifier); err != nil {
			return command.Identity{}, err
		}
		return tenantIdentity(&t), nil
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		return a.Destroy(ctx, &storage.Tenant{Identifier: id})
	})
	group := resource.Noun("tenant", "tenants", "Work with storage tenants", list, command.Get(opts, "tenant", columns, get), tenantUpdate(opts, columns), remove)
	completeStorageSelectors(group, storageCompletion(opts, &storage.Tenant{}, tenantIdentity))
	return group
}

func resolveStorageTenant(ctx context.Context, cmd *cobra.Command, a api.API, input string) (string, error) {
	id, err := storageResolve(ctx, cmd, a, "tenant", input, &storage.Tenant{}, tenantIdentity)
	if err != nil {
		return "", err
	}
	if _, err := command.PathID("tenant", id); err != nil {
		return "", err
	}
	return id, nil
}

func tenantUpdate(opts *globalOptions, columns []resource.Column[storage.Tenant]) *cobra.Command {
	var description string
	var quota float64
	update := command.Update(opts, "tenant", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storage.Tenant, error) {
		if err := command.RequireChanges(cmd, "description", "quota"); err != nil {
			return storage.Tenant{}, err
		}
		body := make(map[string]any)
		if cmd.Flags().Changed("description") {
			body["description"] = description
		}
		if cmd.Flags().Changed("quota") {
			bytes := quota * (1 << 30)
			if bytes < 0 || math.IsNaN(bytes) || math.IsInf(bytes, 0) {
				return storage.Tenant{}, errmap.Usagef("--quota must be a finite non-negative size")
			}
			body["quota"] = bytes
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Tenant{}, err
		}
		id, err := resolveStorageTenant(ctx, cmd, a, input)
		if err != nil {
			return storage.Tenant{}, err
		}
		t := storage.Tenant{Identifier: id}
		err = a.Update(ctx, &storageWrite{IdentifiedObject: &t, body: body, result: &t})
		t.Password = ""
		return t, err
	})
	update.Flags().StringVar(&description, "description", "", "tenant description")
	update.Flags().Float64Var(&quota, "quota", 0, "quota in GiB (0 means unlimited)")
	update.Example = "  anexia storage tenant update storefront --quota 100"
	return update
}
