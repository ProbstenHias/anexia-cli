package cli

import (
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newK8sCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Group("k8s", "Kubernetes clusters, node pools, and kubeconfigs",
		newKubernetesClusterCommand(opts),
		newKubernetesNodePoolCommand(opts),
		newKubernetesKubeconfigCommand(opts),
	)
	cmd.Aliases = []string{"kubernetes"}
	return cmd
}

// clusterCreateFlags builds the cluster payload and leaves omitted boolean
// settings unset so the Engine can apply its own defaults.
func clusterCreateFlags(flags *pflag.FlagSet) func(*kubernetesv1.Cluster) error {
	name := flags.String("name", "", "cluster name")
	location := flags.String("location", "", "location name, code, or identifier where the cluster is created")
	version := flags.String("version", "", "Kubernetes version, empty uses the Engine default")
	needsServiceVMs := flags.Bool("needs-service-vms", false, "create Service VMs")
	natGateways := flags.Bool("enable-nat-gateways", false, "enable NAT gateways")
	lbaas := flags.Bool("enable-lbaas", false, "enable LBaaS")
	autoscaling := flags.Bool("enable-autoscaling", false, "enable autoscaling")
	internalPrefix := flags.String("internal-ipv4-prefix", "", "existing prefix CIDR or identifier; turns off automatic management of this prefix")
	externalPrefix := flags.String("external-ipv4-prefix", "", "existing prefix CIDR or identifier; turns off automatic management of this prefix; must be on a different VLAN from the internal IPv4 prefix")
	externalIPv6Prefix := flags.String("external-ipv6-prefix", "", "existing prefix CIDR or identifier; turns off automatic management of this prefix; must be on a different VLAN from the internal IPv4 prefix")
	allowlist := flags.String("api-server-allowlist", "", "space-separated CIDRs allowed to access the API server")

	return func(cluster *kubernetesv1.Cluster) error {
		if *name == "" {
			return errmap.Usagef("--name is required")
		}
		if *location == "" {
			return errmap.Usagef("--location is required")
		}

		if strings.TrimSpace(*allowlist) == "" {
			return errmap.Usagef("--api-server-allowlist must not be empty")
		}
		cluster.Name = *name
		cluster.Location = corev1.Location{Identifier: *location}
		cluster.Version = *version
		cluster.ApiServerAllowlist = *allowlist
		if flags.Changed("needs-service-vms") {
			cluster.NeedsServiceVMs = new(*needsServiceVMs)
		}
		if flags.Changed("enable-nat-gateways") {
			cluster.EnableNATGateways = new(*natGateways)
		}
		if flags.Changed("enable-lbaas") {
			cluster.EnableLBaaS = new(*lbaas)
		}
		if flags.Changed("enable-autoscaling") {
			cluster.EnableAutoscaling = new(*autoscaling)
		}
		if flags.Changed("internal-ipv4-prefix") {
			cluster.InternalIPv4Prefix = &common.PartialResource{Identifier: *internalPrefix}
			cluster.ManageInternalIPv4Prefix = new(false)
		}
		if flags.Changed("external-ipv4-prefix") {
			cluster.ExternalIPv4Prefix = &common.PartialResource{Identifier: *externalPrefix}
			cluster.ManageExternalIPv4Prefix = new(false)
		}
		if flags.Changed("external-ipv6-prefix") {
			cluster.ExternalIPv6Prefix = &common.PartialResource{Identifier: *externalIPv6Prefix}
			cluster.ManageExternalIPv6Prefix = new(false)
		}
		return nil
	}
}

// validateKubeconfigCluster is stricter than ValidateIdentifier because
// go-anxcloud interpolates the cluster ID into the kubeconfig rule URL.
func validateKubeconfigCluster(id string) error {
	if err := resource.ValidateIdentifier("cluster", id); err != nil {
		return err
	}
	if url.PathEscape(id) != id {
		return errmap.Usagef("invalid cluster identifier %q", id)
	}
	return nil
}

type k8sListItem struct {
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
}

func k8sListColumns() []resource.Column[k8sListItem] {
	return []resource.Column[k8sListItem]{
		{Name: "name", Value: func(i *k8sListItem) string { return i.Name }},
		{Name: "identifier", Value: func(i *k8sListItem) string { return i.Identifier }},
	}
}

func k8sListItems[T any](items []T, summarize func(T) k8sListItem) []k8sListItem {
	result := make([]k8sListItem, len(items))
	for i, item := range items {
		result[i] = summarize(item)
	}
	return result
}
