package cli

import (
	"context"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func lbReference[T any, P lbObject[T]](ctx context.Context, cmd *cobra.Command, opts *globalOptions, noun, input string, filter T, identity func(*T) command.Identity) (string, error) {
	return command.Resolve(ctx, noun, input, func(ctx context.Context) ([]command.Identity, error) {
		return lbReferenceIdentities[T, P](ctx, cmd, opts, filter, identity)
	})
}

func lbReferenceIdentities[T any, P lbObject[T]](ctx context.Context, cmd *cobra.Command, opts *globalOptions, filter T, identity func(*T) command.Identity) ([]command.Identity, error) {
	a, err := opts.API(cmd.Flags())
	if err != nil {
		return nil, err
	}
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.LegacyPage[T](a, P(&filter)))
	return lbIdentities(items, identity), err
}

func lbParent[T any, P lbObject[T], C any](opts *globalOptions, noun string, identity func(*T) command.Identity, apply func(*C, string)) lbPayload[C] {
	return func(ctx context.Context, cmd *cobra.Command, item *C) error {
		if !cmd.Flags().Changed(noun) {
			return nil
		}
		value, err := cmd.Flags().GetString(noun)
		if err != nil {
			return err
		}
		var filter T
		id, err := lbReference[T, P](ctx, cmd, opts, noun, value, filter, identity)
		if err != nil {
			return err
		}
		apply(item, id)
		return nil
	}
}

func lbBackendIdentity(o *lbv1.Backend) command.Identity {
	return command.Identity{ID: o.Identifier, Name: o.Name}
}

func lbIdentityColumns[T any](identity func(*T) command.Identity) []resource.Column[T] {
	return []resource.Column[T]{
		{Name: "name", Value: func(o *T) string { return identity(o).Name }},
		{Name: "identifier", Value: func(o *T) string { return identity(o).ID }},
	}
}

func newLBBackendCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv1.LoadBalancer, *lbv1.LoadBalancer](opts, "load-balancer",
		func(o *lbv1.LoadBalancer) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} },
		func(o *lbv1.Backend, id string) { o.LoadBalancer.Identifier = id })
	return lbCRUD[lbv1.Backend, *lbv1.Backend](opts, lbSpec[lbv1.Backend]{
		noun: "backend", plural: "backends", parent: "load-balancer", filter: parent,
		identity: lbBackendIdentity, identify: func(o *lbv1.Backend, id string) { o.Identifier = id },
		columns: lbIdentityColumns(lbBackendIdentity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.Backend] {
		f := cmd.Flags()
		name := f.String("name", "", "backend name")
		mode := f.String("mode", "", "backend mode ("+string(lbv1.TCP)+", "+string(lbv1.HTTP)+")")
		registerCompletion(cmd, "mode", command.CompleteValues(string(lbv1.TCP), string(lbv1.HTTP)))
		check := f.String("health-check", "", "health check configuration")
		timeout := f.Duration("server-timeout", 0, "server timeout (whole milliseconds)")
		if create {
			f.String("load-balancer", "", "load balancer name or identifier")
			command.Required(cmd, "name", "mode", "load-balancer")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv1.Backend) error {
			if err := command.RequireChanges(cmd, "name", "mode", "health-check", "server-timeout"); err != nil {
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
			if f.Changed("health-check") {
				if *check == "" {
					return errmap.Usagef("--health-check cannot be set to an empty value")
				}
				o.HealthCheck = *check
			}
			if f.Changed("server-timeout") {
				if *timeout <= 0 || *timeout%time.Millisecond != 0 {
					return errmap.Usagef("--server-timeout must be a positive whole number of milliseconds")
				}
				o.ServerTimeout = int(timeout.Milliseconds())
			}
			if create {
				return parent(ctx, cmd, o)
			}
			return nil
		}
	})
}

func lbName(cmd *cobra.Command, name string, target *string) error {
	if !cmd.Flags().Changed("name") {
		return nil
	}
	if strings.TrimSpace(name) == "" {
		return errmap.Usagef("--name must not be empty")
	}
	*target = name
	return nil
}

func newLBServerCommand(opts *globalOptions) *cobra.Command {
	parent := lbParent[lbv1.Backend, *lbv1.Backend](opts, "backend", lbBackendIdentity, func(o *lbv1.Server, id string) { o.Backend.Identifier = id })
	identity := func(o *lbv1.Server) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv1.Server, *lbv1.Server](opts, lbSpec[lbv1.Server]{
		noun: "server", plural: "servers", parent: "backend", filter: parent, identity: identity,
		identify: func(o *lbv1.Server, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.Server] {
		f := cmd.Flags()
		name := f.String("name", "", "server name")
		address := f.String("address", "", "server IP address")
		port := f.Int("port", 0, "server port")
		check := f.String("health-check", "", "server health check")
		if create {
			f.String("backend", "", "backend name or identifier")
			command.Required(cmd, "name", "address", "port", "backend")
		}
		return func(ctx context.Context, cmd *cobra.Command, o *lbv1.Server) error {
			if err := command.RequireChanges(cmd, "name", "address", "port", "health-check"); err != nil {
				return err
			}
			if err := lbName(cmd, *name, &o.Name); err != nil {
				return err
			}
			if f.Changed("address") {
				if ip, err := netip.ParseAddr(*address); err != nil || ip.Zone() != "" {
					return errmap.Usagef("--address must be an IPv4 or IPv6 address")
				}
				o.IP = *address
			}
			if f.Changed("port") {
				if *port < 1 || *port > 65535 {
					return errmap.Usagef("--port must be between 1 and 65535")
				}
				o.Port = *port
			}
			if f.Changed("health-check") {
				if *check == "" {
					return errmap.Usagef("--health-check cannot be set to an empty value")
				}
				o.Check = *check
			}
			if create {
				return parent(ctx, cmd, o)
			}
			return nil
		}
	})
}
