package cli

import (
	"context"
	"net/netip"
	"strings"

	"github.com/spf13/cobra"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func lbFrontendIdentity(o *lbv1.Frontend) command.Identity {
	return command.Identity{ID: o.Identifier, Name: o.Name}
}

func newLBFrontendCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv1.LoadBalancer, *lbv1.LoadBalancer](opts, "load-balancer",
		func(o *lbv1.LoadBalancer) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} },
		func(o *lbv1.Frontend, id string) { o.LoadBalancer = &lbv1.LoadBalancer{Identifier: id} })
	return lbCRUD[lbv1.Frontend, *lbv1.Frontend](opts, lbSpec[lbv1.Frontend]{
		noun: "frontend", plural: "frontends", parent: "load-balancer", filter: parent,
		identity: lbFrontendIdentity, identify: func(o *lbv1.Frontend, id string) { o.Identifier = id },
		columns: lbIdentityColumns(lbFrontendIdentity),
		complete: func(cmd *cobra.Command, get func(context.Context, *cobra.Command, string) (lbv1.Frontend, error)) {
			registerCompletion(cmd, "default-backend", lbDefaultBackendCompletion(opts, parent, get))
		},
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.Frontend] {
		f := cmd.Flags()
		name := f.String("name", "", "frontend name")
		mode := f.String("mode", "", "frontend mode ("+string(lbv1.TCP)+", "+string(lbv1.HTTP)+")")
		registerCompletion(cmd, "mode", command.CompleteValues(string(lbv1.TCP), string(lbv1.HTTP)))
		timeout := f.Duration("client-timeout", 0, "client timeout")
		backend := f.String("default-backend", "", "default backend name or identifier")
		if create {
			f.String("load-balancer", "", "load balancer name or identifier")
			command.Required(cmd, "name", "mode", "load-balancer")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv1.Frontend) error {
			if err := command.RequireChanges(cmd, "name", "mode", "client-timeout", "default-backend"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if f.Changed("mode") {
				m := lbv1.Mode(strings.ToLower(*mode))
				if m != lbv1.TCP && m != lbv1.HTTP {
					return errmap.Usagef("--mode must be %s or %s", lbv1.TCP, lbv1.HTTP)
				}
				o.Mode = m
			}
			if f.Changed("client-timeout") {
				if *timeout <= 0 {
					return errmap.Usagef("--client-timeout must be positive")
				}
				o.ClientTimeout = timeout.String()
			}
			if create {
				if err := parent(ctx, cmd, o); err != nil {
					return err
				}
			}
			if o.LoadBalancer == nil || o.LoadBalancer.Identifier == "" {
				return errmap.Usagef("frontend has no load balancer")
			}
			if f.Changed("default-backend") {
				filter := lbv1.Backend{LoadBalancer: *o.LoadBalancer}
				id, err := lbReference[lbv1.Backend, *lbv1.Backend](ctx, cmd, opts, "default-backend", *backend, filter, lbBackendIdentity)
				if err != nil {
					return err
				}
				o.DefaultBackend = &lbv1.Backend{Identifier: id}
			}
			// The SDK request hook dereferences both references unconditionally.
			if o.DefaultBackend == nil {
				o.DefaultBackend = &lbv1.Backend{}
			}
			return nil
		}
	})
}

func newLBBindCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv1.Frontend, *lbv1.Frontend](opts, "frontend", lbFrontendIdentity,
		func(o *lbv1.Bind, id string) { o.Frontend.Identifier = id })
	identity := func(o *lbv1.Bind) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv1.Bind, *lbv1.Bind](opts, lbSpec[lbv1.Bind]{
		noun: "bind", plural: "binds", parent: "frontend", filter: parent, identity: identity,
		identify: func(o *lbv1.Bind, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.Bind] {
		f := cmd.Flags()
		name := f.String("name", "", "bind name")
		address := f.String("address", "", "bind IP address")
		port := f.Int("port", 0, "listener port")
		tls := f.Bool("tls", false, "enable TLS")
		path := f.String("certificate-path", "", "certificate path on the load balancer")
		if create {
			f.String("frontend", "", "frontend name or identifier")
			command.Required(cmd, "name", "address", "port", "frontend")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv1.Bind) error {
			if err := command.RequireChanges(cmd, "name", "address", "port", "tls", "certificate-path"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if f.Changed("address") {
				if ip, err := netip.ParseAddr(*address); err != nil || ip.Zone() != "" {
					return errmap.Usagef("--address must be an IPv4 or IPv6 address")
				}
				o.Address = *address
			}
			if f.Changed("port") {
				if *port < 1 || *port > 65535 {
					return errmap.Usagef("--port must be between 1 and 65535")
				}
				o.Port = *port
			}
			if f.Changed("tls") {
				o.SSL = *tls
			}
			if f.Changed("certificate-path") {
				if *path == "" {
					return errmap.Usagef("--certificate-path cannot be set to an empty value")
				}
				o.SslCertificatePath = *path
			}
			if create {
				return parent(ctx, cmd, o)
			}
			return nil
		}
	})
}
