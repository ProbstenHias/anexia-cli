package cli

import (
	"context"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	ssi "go.anx.io/go-anxcloud/pkg/dynamicvolume/storageserverinterface"
	"go.anx.io/go-anxcloud/pkg/ipam/address"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type serverInterfaceSummary common.PartialResource

const interfaceNoun = "server-interface"

func interfaceAPI(opts *globalOptions, cmd *cobra.Command) (ssi.API, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	return ssi.NewAPI(c), nil
}

func interfaceGet(ctx context.Context, cmd *cobra.Command, a ssi.API, input string) (ssi.StorageServerInterface, error) {
	id, err := command.Resolve(ctx, interfaceNoun, input, func(ctx context.Context) ([]command.Identity, error) { return interfaceIdentities(ctx, cmd, a) })
	if err != nil {
		return ssi.StorageServerInterface{}, err
	}
	return interfaceGetID(ctx, a, id)
}

func interfaceGetID(ctx context.Context, a ssi.API, id string) (ssi.StorageServerInterface, error) {
	// The SDK encodes URL.Path after joining segments; pre-escaping would double-encode it.
	if _, err := command.PathID(interfaceNoun, id); err != nil {
		return ssi.StorageServerInterface{}, err
	}
	item, err := a.GetByID(ctx, id)
	item.Identifier = id
	item.CriticalOperationPassword = ""
	return item, err
}

func interfaceAddress(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	return command.Resolve(ctx, "IP address", input, func(ctx context.Context) ([]command.Identity, error) {
		return interfaceAddressIdentities(ctx, cmd, opts, input)
	})
}

func newStorageInterface(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[ssi.StorageServerInterface]{
		{Name: "name", Value: func(item *ssi.StorageServerInterface) string { return item.Name }},
		{Name: "IP address", Value: func(item *ssi.StorageServerInterface) string {
			if item.IpAddress == nil {
				return ""
			}
			if item.IpAddress.Name != "" {
				return item.IpAddress.Name
			}
			return item.IpAddress.Identifier
		}},
		{Name: "identifier", Value: func(item *ssi.StorageServerInterface) string { return item.Identifier }},
	}
	list := command.List(opts, "server interfaces", []resource.Column[serverInterfaceSummary]{
		{Name: "name", Value: func(item *serverInterfaceSummary) string { return item.Name }},
		{Name: "identifier", Value: func(item *serverInterfaceSummary) string { return item.Identifier }},
	}, func(ctx context.Context, cmd *cobra.Command, limit int) ([]serverInterfaceSummary, error) {
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return nil, err
		}
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, a.Get)
		result := make([]serverInterfaceSummary, 0, len(items))
		for _, item := range items {
			result = append(result, serverInterfaceSummary(item))
		}
		return result, err
	})
	get := func(ctx context.Context, cmd *cobra.Command, input string) (ssi.StorageServerInterface, error) {
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return ssi.StorageServerInterface{}, err
		}
		return interfaceGet(ctx, cmd, a, input)
	}
	remove := command.Delete(opts, interfaceNoun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		item, err := get(ctx, cmd, input)
		return command.Identity{ID: item.Identifier, Name: item.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return err
		}
		return a.DeleteByID(ctx, id)
	})
	group := resource.Noun(interfaceNoun, "server-interfaces", "Work with storage server interfaces", list, command.Get(opts, interfaceNoun, columns, get), interfaceCreate(opts, columns), interfaceUpdate(opts, columns), remove)
	completeStorageSelectors(group, command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return nil, err
		}
		return interfaceIdentities(ctx, cmd, a)
	}))
	return group
}

func interfaceCreate(opts *globalOptions, columns []resource.Column[ssi.StorageServerInterface]) *cobra.Command {
	var name, ip string
	create := command.Create(opts, interfaceNoun, columns, func(ctx context.Context, cmd *cobra.Command) (ssi.StorageServerInterface, error) {
		if err := storageTextFlags(cmd, "name", "ip-address"); err != nil {
			return ssi.StorageServerInterface{}, err
		}
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return ssi.StorageServerInterface{}, err
		}
		id, err := interfaceAddress(ctx, cmd, opts, ip)
		if err != nil {
			return ssi.StorageServerInterface{}, err
		}
		item, err := a.Create(ctx, ssi.Definition{Name: name, IpAddress: id})
		item.CriticalOperationPassword = ""
		return item, err
	})
	create.Flags().StringVar(&name, "name", "", "server interface name")
	create.Flags().StringVar(&ip, "ip-address", "", "IP address name or identifier")
	registerCompletion(create, "ip-address", command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		return interfaceAddressIdentities(ctx, cmd, opts, prefix)
	}))
	command.Required(create, "name", "ip-address")
	create.Example = "  anexia storage server-interface create --name storage-net --ip-address 192.0.2.20"
	return create
}

func interfaceUpdate(opts *globalOptions, columns []resource.Column[ssi.StorageServerInterface]) *cobra.Command {
	var name, ip string
	update := command.Update(opts, interfaceNoun, columns, func(ctx context.Context, cmd *cobra.Command, input string) (ssi.StorageServerInterface, error) {
		if err := command.RequireChanges(cmd, "name", "ip-address"); err != nil {
			return ssi.StorageServerInterface{}, err
		}
		if err := storageTextFlags(cmd, "name", "ip-address"); err != nil {
			return ssi.StorageServerInterface{}, err
		}
		a, err := interfaceAPI(opts, cmd)
		if err != nil {
			return ssi.StorageServerInterface{}, err
		}
		current, err := interfaceGet(ctx, cmd, a, input)
		if err != nil {
			return ssi.StorageServerInterface{}, err
		}
		patch := ssi.Definition{Name: current.Name}
		if cmd.Flags().Changed("name") {
			patch.Name = name
		}
		if cmd.Flags().Changed("ip-address") {
			patch.IpAddress, err = interfaceAddress(ctx, cmd, opts, ip)
			if err != nil {
				return ssi.StorageServerInterface{}, err
			}
		} else if current.IpAddress != nil {
			patch.IpAddress = current.IpAddress.Identifier
		}
		if patch.IpAddress == "" {
			return ssi.StorageServerInterface{}, errmap.Usagef("the current IP address has no identifier; specify --ip-address")
		}
		item, err := a.Update(ctx, current.Identifier, patch)
		item.CriticalOperationPassword = ""
		return item, err
	})
	update.Flags().StringVar(&name, "name", "", "new server interface name")
	update.Flags().StringVar(&ip, "ip-address", "", "new IP address name or identifier")
	registerCompletion(update, "ip-address", command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		return interfaceAddressIdentities(ctx, cmd, opts, prefix)
	}))
	update.Example = "  anexia storage server-interface update storage-net --ip-address 192.0.2.21"
	return update
}

func interfaceIdentities(ctx context.Context, cmd *cobra.Command, a ssi.API) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, a.Get)
	ids := make([]command.Identity, 0, len(items))
	for _, item := range items {
		ids = append(ids, command.Identity{ID: item.Identifier, Name: item.Name})
	}
	return ids, err
}

func interfaceAddressIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions, search string) ([]command.Identity, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	a := address.NewAPI(c)
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, func(ctx context.Context, page, limit int) ([]address.Summary, error) {
		return a.List(ctx, page, limit, search)
	})
	ids := make([]command.Identity, 0, len(items))
	for _, item := range items {
		ids = append(ids, command.Identity{ID: item.ID, Name: item.Name})
	}
	return ids, err
}
