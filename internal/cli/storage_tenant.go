package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"

	"go.anx.io/go-anxcloud/pkg/apis/common"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"
	"go.anx.io/go-anxcloud/pkg/client"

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
	return resource.Noun("tenant", "tenants", "Work with storage tenants", list, command.Get(opts, "tenant", columns, get), tenantCreate(opts, columns), tenantUpdate(opts, columns), remove)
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

type tenantWriteFlags struct {
	name, description, user, passwordFile string
	quota                                 float64
}

func (f *tenantWriteFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.name, "name", "", "tenant name")
	flags.StringVar(&f.description, "description", "", "tenant description")
	flags.StringVar(&f.user, "user", "", "backend username")
	flags.StringVar(&f.passwordFile, "password-file", "", "read the backend password from a file or - for stdin")
	flags.Float64Var(&f.quota, "quota", 0, "quota in GiB (0 means unlimited)")
}

func (f tenantWriteFlags) payload(cmd *cobra.Command) (storage.Tenant, error) {
	for _, field := range []struct{ flag, value string }{{"name", f.name}, {"description", f.description}, {"user", f.user}, {"password-file", f.passwordFile}} {
		if cmd.Flags().Changed(field.flag) && strings.TrimSpace(field.value) == "" {
			return storage.Tenant{}, errmap.Usagef("--%s must not be empty", field.flag)
		}
	}
	t := storage.Tenant{Name: f.name, Description: f.description, UserName: f.user}
	if cmd.Flags().Changed("quota") {
		quota := f.quota * (1 << 30)
		if quota < 0 || math.IsNaN(quota) || math.IsInf(quota, 0) {
			return storage.Tenant{}, errmap.Usagef("--quota must be a finite non-negative size")
		}
		t.Quota = &quota
	}
	if f.passwordFile != "" {
		raw, err := command.ReadInput(cmd.InOrStdin(), f.passwordFile)
		if err != nil {
			return storage.Tenant{}, fmt.Errorf("reading tenant password: %w", err)
		}
		t.Password = strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
		if t.Password == "" {
			return storage.Tenant{}, errmap.Usagef("--password-file must contain a password")
		}
	}
	return t, nil
}

func tenantCreate(opts *globalOptions, columns []resource.Column[storage.Tenant]) *cobra.Command {
	var flags tenantWriteFlags
	var backend, customer, reseller string
	var share bool
	create := command.Create(opts, "tenant", columns, func(ctx context.Context, cmd *cobra.Command) (storage.Tenant, error) {
		t, err := flags.payload(cmd)
		if err != nil {
			return t, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Tenant{}, err
		}
		id, err := storageResolve(ctx, cmd, a, "backend", backend, &storage.S3Backend{}, func(b *storage.S3Backend) command.Identity { return command.Identity{ID: b.Identifier, Name: b.Name} })
		if err != nil {
			return storage.Tenant{}, err
		}
		for _, field := range []struct{ flag, value string }{{"customer", customer}, {"reseller", reseller}} {
			if cmd.Flags().Changed(field.flag) && strings.TrimSpace(field.value) == "" {
				return storage.Tenant{}, errmap.Usagef("--%s must not be empty", field.flag)
			}
		}
		if cmd.Flags().Changed("share") && !share {
			return storage.Tenant{}, errmap.Usagef("omit --share to use the default; the API client cannot send --share=false")
		}
		t.Backend = common.PartialResource{Identifier: id}
		t.CustomerIdentifier, t.ResellerIdentifier, t.Share = customer, reseller, share
		err = a.Create(ctx, &t)
		return tenantWriteResult(&t, err)
	})
	flags.register(create)
	create.Flags().StringVar(&backend, "backend", "", "backend name or identifier")
	create.Flags().StringVar(&customer, "customer", "", "customer identifier")
	create.Flags().StringVar(&reseller, "reseller", "", "reseller identifier")
	create.Flags().BoolVar(&share, "share", false, "share the tenant")
	command.Required(create, "name", "backend")
	return create
}

func tenantUpdate(opts *globalOptions, columns []resource.Column[storage.Tenant]) *cobra.Command {
	var flags tenantWriteFlags
	update := command.Update(opts, "tenant", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storage.Tenant, error) {
		if err := command.RequireChanges(cmd, "name", "description", "user", "password-file", "quota"); err != nil {
			return storage.Tenant{}, err
		}
		t, err := flags.payload(cmd)
		if err != nil {
			return t, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storage.Tenant{}, err
		}
		t.Identifier, err = resolveStorageTenant(ctx, cmd, a, input)
		if err != nil {
			return storage.Tenant{}, err
		}
		err = a.Update(ctx, &t)
		return tenantWriteResult(&t, err)
	})
	flags.register(update)
	return update
}

func tenantWriteResult(t *storage.Tenant, err error) (storage.Tenant, error) {
	t.Password = ""
	if err != nil {
		// Engine validation errors can echo the password field.
		var response *client.ResponseError
		if errors.As(err, &response) {
			clean := &client.ResponseError{}
			clean.ErrorData.Code = response.ErrorData.Code
			if response.Response != nil {
				clean.ErrorData.Code = response.Response.StatusCode
			}
			return *t, clean
		}
		return *t, err
	}
	return *t, nil
}
