package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"github.com/anexia/go-anxsdk/v1/lbaas"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	"go.anx.io/go-anxcloud/pkg/apis/common/gs"
	lbv2 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v2"
	"go.anx.io/go-anxcloud/pkg/ipam/address"
	"go.anx.io/go-anxcloud/pkg/ipam/prefix"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func lbClusterIdentity(o *lbv2.Cluster) command.Identity {
	return command.Identity{ID: o.Identifier, Name: o.Name}
}

func newLBClusterCommand(opts *globalOptions) *cobra.Command {
	return lbCRUD[lbv2.Cluster, *lbv2.Cluster](opts, lbSpec[lbv2.Cluster]{
		noun: "cluster", plural: "clusters", identity: lbClusterIdentity, identify: func(o *lbv2.Cluster, id string) { o.Identifier = id }, columns: lbIdentityColumns(lbClusterIdentity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv2.Cluster] {
		f := cmd.Flags()
		name := f.String("name", "", "cluster name")
		impl := f.String("implementation", "", "proxy implementation ("+string(lbv2.LoadBalancerImplementationHAProxy)+")")
		registerCompletion(cmd, "implementation", command.CompleteValues(string(lbv2.LoadBalancerImplementationHAProxy)))

		replicas := f.Int("replicas", 0, "node replica count")
		front := f.StringSlice("frontend-prefixes", nil, "frontend prefix names or identifiers")
		back := f.StringSlice("backend-prefixes", nil, "backend prefix names or identifiers")
		registerCompletion(cmd, "frontend-prefixes", lbPartialCompletion(opts, lbPrefixIdentities))
		registerCompletion(cmd, "backend-prefixes", lbPartialCompletion(opts, lbPrefixIdentities))
		if create {
			command.Required(cmd, "name", "implementation")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv2.Cluster) error {
			if err := command.RequireChanges(cmd, "name", "implementation", "replicas", "frontend-prefixes", "backend-prefixes"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if f.Changed("implementation") {
				if *impl != string(lbv2.LoadBalancerImplementationHAProxy) {
					return errmap.Usagef("--implementation must be %s", lbv2.LoadBalancerImplementationHAProxy)
				}
				o.Implementation = lbv2.LoadBalancerImplementation(*impl)
			}
			if f.Changed("replicas") {
				if *replicas < 0 {
					return errmap.Usagef("--replicas must not be negative")
				}
				o.Replicas = replicas
			}
			if err := lbPartialList(ctx, cmd, opts, "frontend-prefixes", *front, &o.FrontendPrefixes, lbPrefixReference); err != nil {
				return err
			}
			return lbPartialList(ctx, cmd, opts, "backend-prefixes", *back, &o.BackendPrefixes, lbPrefixReference)
		}
	})
}

func newLBNodeCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv2.Cluster, *lbv2.Cluster](opts, "cluster", lbClusterIdentity, func(o *lbv2.Node, id string) { o.Cluster = &common.PartialResource{Identifier: id} })
	identity := func(o *lbv2.Node) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv2.Node, *lbv2.Node](opts, lbSpec[lbv2.Node]{
		noun: "node", plural: "nodes", parent: "cluster", filter: parent, identity: identity, identify: func(o *lbv2.Node, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv2.Node] {
		name := cmd.Flags().String("name", "", "node name")
		if create {
			cmd.Flags().String("cluster", "", "cluster name or identifier")
			command.Required(cmd, "name", "cluster")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv2.Node) error {
			if err := command.RequireChanges(cmd, "name"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if create {
				return parent(ctx, cmd, o)
			}
			return nil
		}
	})
}

func newLBClusterBalancerCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv2.Cluster, *lbv2.Cluster](opts, "cluster", lbClusterIdentity, func(o *lbv2.LoadBalancer, id string) { o.Cluster = &common.PartialResource{Identifier: id} })
	identity := func(o *lbv2.LoadBalancer) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv2.LoadBalancer, *lbv2.LoadBalancer](opts, lbSpec[lbv2.LoadBalancer]{
		noun: "cluster-load-balancer", plural: "cluster-load-balancers", parent: "cluster", filter: parent, identity: identity,
		identify: func(o *lbv2.LoadBalancer, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv2.LoadBalancer] {
		name := cmd.Flags().String("name", "", "load balancer name")
		file := cmd.Flags().String("definition-file", "", "JSON frontend and backend definition file (- for stdin)")
		ips := cmd.Flags().StringSlice("frontend-addresses", nil, "frontend address names or identifiers")
		certs := cmd.Flags().StringSlice("certificates", nil, "certificate names or identifiers")
		registerCompletion(cmd, "frontend-addresses", lbPartialCompletion(opts, lbAddressIdentities))
		registerCompletion(cmd, "certificates", lbPartialCompletion(opts, lbCertificateIdentities))
		if create {
			cmd.Flags().String("cluster", "", "cluster name or identifier")
			command.Required(cmd, "name", "cluster")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv2.LoadBalancer) error {
			if err := command.RequireChanges(cmd, "name", "definition-file", "frontend-addresses", "certificates"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if cmd.Flags().Changed("definition-file") {
				if *file == "" {
					return errmap.Usagef("--definition-file must not be empty")
				}
				data, err := command.ReadInput(cmd.InOrStdin(), *file)
				if err != nil {
					return err
				}
				var definition struct {
					Frontends []lbv2.Frontend `json:"frontends"`
					Backends  []lbv2.Backend  `json:"backends"`
				}
				dec := json.NewDecoder(bytes.NewReader(data))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&definition); err != nil {
					return errmap.Usagef("invalid --definition-file: %v", err)
				}
				if err := dec.Decode(&struct{}{}); err != io.EOF {
					return errmap.Usagef("invalid --definition-file: expected exactly one JSON object")
				}
				if definition.Frontends == nil || definition.Backends == nil {
					return errmap.Usagef("--definition-file must contain frontends and backends arrays")
				}
				o.Definition = &lbv2.Definition{Frontends: definition.Frontends, Backends: definition.Backends}
			}
			if err := lbPartialList(ctx, cmd, opts, "frontend-addresses", *ips, &o.FrontendIPs, lbAddressReference); err != nil {
				return err
			}
			if err := lbPartialList(ctx, cmd, opts, "certificates", *certs, &o.SSLCertificates, lbCertificateReference); err != nil {
				return err
			}
			if create {
				return parent(ctx, cmd, o)
			}
			return nil
		}
	})
}

type lbPartialResolver func(context.Context, *cobra.Command, *globalOptions, string) (string, error)

func lbPrefixReference(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	return command.Resolve(ctx, "prefix", input, func(ctx context.Context) ([]command.Identity, error) { return lbPrefixIdentities(ctx, cmd, opts) })
}

func lbPrefixIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions) ([]command.Identity, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	a := prefix.NewAPI(c)
	return command.Walk(ctx, cmd.ErrOrStderr(), 0, func(ctx context.Context, page, limit int) ([]command.Identity, error) {
		items, err := a.List(ctx, page, limit, "")
		ids := make([]command.Identity, len(items))
		for i, o := range items {
			ids[i] = command.Identity{ID: o.ID, Name: o.Name}
		}
		return ids, err
	})
}

func lbAddressReference(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	return command.Resolve(ctx, "address", input, func(ctx context.Context) ([]command.Identity, error) { return lbAddressIdentities(ctx, cmd, opts) })
}

func lbAddressIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions) ([]command.Identity, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	a := address.NewAPI(c)
	return command.Walk(ctx, cmd.ErrOrStderr(), 0, func(ctx context.Context, page, limit int) ([]command.Identity, error) {
		items, err := a.List(ctx, page, limit, "")
		ids := make([]command.Identity, len(items))
		for i, o := range items {
			ids[i] = command.Identity{ID: o.ID, Name: o.Name}
		}
		return ids, err
	})
}

func lbCertificateReference(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	return command.Resolve(ctx, "certificate", input, func(ctx context.Context) ([]command.Identity, error) { return lbCertificateIdentities(ctx, cmd, opts) })
}

func lbCertificateIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions) ([]command.Identity, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, err
	}
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(sdk.V1().LBaaS().Ssls().ListPageFetcher(lbaas.SslListParams{})))
	ids := make([]command.Identity, len(items))
	for i, o := range items {
		ids[i] = command.Identity{ID: o.Identifier, Name: o.Name}
	}
	return ids, err
}

func lbPartialList(ctx context.Context, cmd *cobra.Command, opts *globalOptions, flag string, values []string, target **gs.PartialResourceList, resolve lbPartialResolver) error {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	if len(values) == 0 {
		return errmap.Usagef("--%s must not be empty", flag)
	}
	entries := make(gs.PartialResourceList, 0, len(values))
	for _, value := range values {
		id, err := resolve(ctx, cmd, opts, value)
		if err != nil {
			return err
		}
		entries = append(entries, common.PartialResource{Identifier: id})
	}
	*target = &entries
	return nil
}
