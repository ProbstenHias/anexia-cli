package cli

import (
	"context"
	"net/netip"
	"strings"

	"github.com/spf13/cobra"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLBLoadBalancerCommand(opts *globalOptions) *cobra.Command {
	return lbCRUD[lbv1.LoadBalancer, *lbv1.LoadBalancer](opts, lbSpec[lbv1.LoadBalancer]{
		noun: "load-balancer", plural: "load-balancers",
		identity: func(o *lbv1.LoadBalancer) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} },
		identify: func(o *lbv1.LoadBalancer, id string) { o.Identifier = id },
		columns: []resource.Column[lbv1.LoadBalancer]{
			{Name: "name", Value: func(o *lbv1.LoadBalancer) string { return o.Name }},
			{Name: "address", Value: func(o *lbv1.LoadBalancer) string { return o.IpAddress }},
			{Name: "state", Value: func(o *lbv1.LoadBalancer) string { return o.State.State.Text }},
			{Name: "identifier", Value: func(o *lbv1.LoadBalancer) string { return o.Identifier }},
		},
	}, lbLoadBalancerFlags)
}

func lbLoadBalancerFlags(cmd *cobra.Command, create bool) lbPayload[lbv1.LoadBalancer] {
	f := cmd.Flags()
	name := f.String("name", "", "load balancer name")
	address := f.String("address", "", "load balancer IP address")
	if create {
		command.Required(cmd, "name", "address")
	}
	return func(_ context.Context, cmd *cobra.Command, o *lbv1.LoadBalancer) error {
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
