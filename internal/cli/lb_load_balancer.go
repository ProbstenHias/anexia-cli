package cli

import (
	"context"
	"net/netip"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLBLoadBalancerCommand(opts *globalOptions) *cobra.Command {
	return lbCRUD[lbLoadBalancer, *lbLoadBalancer](opts, lbSpec[lbLoadBalancer]{
		noun: "load-balancer", plural: "load-balancers",
		identity: func(o *lbLoadBalancer) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} },
		identify: func(o *lbLoadBalancer, id string) { o.Identifier = id },
		columns: []resource.Column[lbLoadBalancer]{
			{Name: "name", Value: func(o *lbLoadBalancer) string { return o.Name }},
			{Name: "address", Value: func(o *lbLoadBalancer) string { return o.IpAddress }},
			{Name: "identifier", Value: func(o *lbLoadBalancer) string { return o.Identifier }},
		},
	}, lbLoadBalancerFlags)
}

func lbLoadBalancerFlags(cmd *cobra.Command, create bool) lbPayload[lbLoadBalancer] {
	f := cmd.Flags()
	name := f.String("name", "", "load balancer name")
	address := f.String("address", "", "load balancer IP address")
	if create {
		command.Required(cmd, "name", "address")
	}
	return func(_ context.Context, cmd *cobra.Command, o *lbLoadBalancer) error {
		if err := command.RequireChanges(cmd, "name", "address"); err != nil {
			return err
		}
		if f.Changed("name") {
			if strings.TrimSpace(*name) == "" {
				return errmap.Usagef("--name must not be empty")
			}
			o.Name = *name
		}
		if f.Changed("address") {
			if ip, err := netip.ParseAddr(*address); err != nil || ip.Zone() != "" {
				return errmap.Usagef("--address must be an IPv4 or IPv6 address")
			}
			o.IpAddress = *address
		}
		return nil
	}
}
