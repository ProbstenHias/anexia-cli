package cli

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/ipam"
	"github.com/spf13/cobra"
	oldcommon "go.anx.io/go-anxcloud/pkg/apis/common"
	k8sv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func k8sResolvePrefixes(ctx context.Context, cmd *cobra.Command, prefixes ipam.PrefixAPI, c *k8sv1.Cluster) error {
	for _, ref := range []struct {
		flag  string
		value *oldcommon.PartialResource
		ipv4  bool
	}{
		{flag: "internal-ipv4-prefix", value: c.InternalIPv4Prefix, ipv4: true},
		{flag: "external-ipv4-prefix", value: c.ExternalIPv4Prefix, ipv4: true},
		{flag: "external-ipv6-prefix", value: c.ExternalIPv6Prefix},
	} {
		if ref.value == nil || common.IsEngineIdentifier(ref.value.Identifier) {
			continue
		}
		cidr, err := netip.ParsePrefix(ref.value.Identifier)
		if err != nil || cidr.Addr().Is4() != ref.ipv4 {
			return errmap.Usagef("--%s needs a CIDR of the correct IP family or a prefix identifier", ref.flag)
		}
		id, err := command.Resolve(ctx, "prefix", cidr.Masked().String(), func(ctx context.Context) ([]command.Identity, error) {
			items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(prefixes.ListPageFetcher(ipam.PrefixListParams{})))
			ids := make([]command.Identity, 0, len(items))
			for i := range items {
				item := &items[i]
				p, err := netip.ParsePrefix(item.Name)
				if err == nil {
					ids = append(ids, command.Identity{ID: item.Identifier, Name: p.Masked().String()})
				}
			}
			return ids, err
		})
		if err != nil {
			return fmt.Errorf("resolving --%s: %w", ref.flag, err)
		}
		ref.value.Identifier = id
	}
	return nil
}
