package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	sdkK8s "github.com/anexia/go-anxsdk/v2/kubernetes"

	"github.com/spf13/cobra"
	k8sv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type k8sPatch struct {
	id, collection string
	fields         map[string]any
}

func (p *k8sPatch) GetIdentifier(context.Context) (string, error) { return p.id, nil }
func (p *k8sPatch) EndpointURL(context.Context) (*url.URL, error) {
	return url.Parse("/api/kubernetes/v2/" + p.collection)
}
func (p *k8sPatch) FilterAPIRequestBody(context.Context) (any, error) { return p.fields, nil }
func (*k8sPatch) FilterAPIRequest(_ context.Context, r *http.Request) (*http.Request, error) {
	r.Method = http.MethodPatch
	return r, nil
}

func newK8sClusterSettings(opts *globalOptions, columns []resource.Column[k8sv1.Cluster]) *cobra.Command {
	texts := map[string]k8sSetting{
		"name":                        {"name", "new cluster name"},
		"api-server-allowlist":        {"apiserver_allowlist", "space-separated CIDRs allowed to reach the API server; replace the existing set"},
		"maintenance-window-start":    {"maintenance_window_start_time", "start of the maintenance window as Engine text; use the format shown in the Engine"},
		"maintenance-window-duration": {"maintenance_window_duration", "length of the maintenance window as Engine text; use the format shown in the Engine"},
	}
	bools := map[string]k8sSetting{
		"enable-autoscaling":        {"autoscaling", "allow node pools configured for autoscaling to change size"},
		"enable-persistent-storage": {"enable_persistent_storage", "enable persistent storage for cluster workloads"},
	}
	update := command.Update(opts, "cluster", columns, func(ctx context.Context, cmd *cobra.Command, input string) (k8sv1.Cluster, error) {
		fields, err := k8sChanged(cmd, texts, bools)
		if err != nil {
			return k8sv1.Cluster{}, err
		}
		if len(fields) == 0 {
			return k8sv1.Cluster{}, errmap.Usagef("nothing to update")
		}

		if name, ok := fields["name"].(*string); ok && strings.TrimSpace(*name) == "" {
			return k8sv1.Cluster{}, errmap.Usagef("--name must not be empty")
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return k8sv1.Cluster{}, err
		}
		c, err := k8sReadCluster(ctx, cmd, a, input)
		if err != nil {
			return c, err
		}
		if err := validateKubeconfigCluster(c.Identifier); err != nil {
			return k8sv1.Cluster{}, err
		}
		err = a.Update(ctx, &k8sPatch{id: c.Identifier, collection: "cluster", fields: fields})
		if err != nil {
			return k8sv1.Cluster{}, err
		}
		c = k8sv1.Cluster{Identifier: c.Identifier}
		if err := a.Get(ctx, &c); err != nil {
			return c, fmt.Errorf("update was applied, but reading it back failed: %w", err)
		}
		c.KubeConfig = nil
		return c, nil
	})
	update.Example = "  anexia k8s cluster update 0123456789abcdef0123456789abcdef --enable-autoscaling"
	k8sSettingFlags(update, texts, bools)
	return update
}

type k8sSetting struct{ field, help string }

func k8sSettingFlags(cmd *cobra.Command, texts, bools map[string]k8sSetting) {
	for flag, setting := range texts {
		cmd.Flags().String(flag, "", setting.help)
	}
	for flag, setting := range bools {
		cmd.Flags().Bool(flag, false, setting.help)
	}
}

func k8sChanged(cmd *cobra.Command, texts, bools map[string]k8sSetting) (map[string]any, error) {
	fields := make(map[string]any)
	for flag, setting := range texts {
		if cmd.Flags().Changed(flag) {
			v, err := cmd.Flags().GetString(flag)
			if err != nil {
				return nil, err
			}
			fields[setting.field] = &v
		}
	}
	for flag, setting := range bools {
		if cmd.Flags().Changed(flag) {
			v, err := cmd.Flags().GetBool(flag)
			if err != nil {
				return nil, err
			}
			fields[setting.field] = &v
		}
	}
	return fields, nil
}

func newK8sNodePoolUpdate(opts *globalOptions, columns []resource.Column[k8sv1.NodePool]) *cobra.Command {
	texts := map[string]k8sSetting{
		"name":                  {"name", "new node pool name"},
		"sync-source":           {"syncsource", "which system manages the node pool configuration: engine or cluster"},
		"cpu-performance-type":  {"cpu_performance_type", "CPU tier: best-effort, standard, enterprise, performance, or performance-plus"},
		"operating-system":      {"operating_system", "operating system for nodes (Flatcar Linux)"},
		"disk-performance-type": {"disk_performance_type", "boot disk tier: STD1 through STD5 or ENT1 through ENT6"},
		"dns-ipv4-primary":      {"dns_v4_1", "primary DNS server IPv4 address"},
		"dns-ipv4-secondary":    {"dns_v4_2", "secondary DNS server IPv4 address"},
		"dns-ipv6-primary":      {"dns_v6_1", "primary DNS server IPv6 address"},
		"dns-ipv6-secondary":    {"dns_v6_2", "secondary DNS server IPv6 address"},
		"taints":                {"taints", "Kubernetes taints in Engine text format (key=value:effect); replace the existing set"},
		"labels":                {"labels", "Kubernetes labels in Engine text format (key=value); replace the existing set"},
		"annotations":           {"annotations", "Kubernetes annotations in Engine text format (key=value); replace the existing set"},
		"ssh-public-keys":       {"sshpubkeys", "OpenSSH public keys in Engine text format; replace the existing set"},
	}
	bools := map[string]k8sSetting{
		"autoscaler-enabled": {"autoscaler_enabled", "let the Kubernetes autoscaler change the node count"},
		"dns-override-ipv4":  {"dns_override_ipv4", "use the configured IPv4 DNS servers instead of defaults"},
		"dns-override-ipv6":  {"dns_override_ipv6", "use the configured IPv6 DNS servers instead of defaults"},
	}
	numbers := map[string]k8sSetting{
		"replicas":             {"replicas", "desired number of nodes"},
		"cpus":                 {"cpus", "CPU cores per node (1 to 16)"},
		"memory":               {"memory", "RAM per node in GiB (2 to 64)"},
		"disk":                 {"disk_size", "boot disk size per node in GiB (20 to 1600)"},
		"autoscaler-min-nodes": {"autoscaler_min_nodes", "minimum node count when autoscaling"},
		"autoscaler-max-nodes": {"autoscaler_max_nodes", "maximum node count when autoscaling"},
	}
	syncSources := []string{string(sdkK8s.SyncSourceEngine), string(sdkK8s.SyncSourceCluster)}
	cpuTiers := []string{string(sdkK8s.CPUPerformanceTypeBestEffort), string(sdkK8s.CPUPerformanceTypeStandard), string(sdkK8s.CPUPerformanceTypeEnterprise), string(sdkK8s.CPUPerformanceTypePerformance), string(sdkK8s.CPUPerformanceTypePerformancePlus)}
	update := command.Update(opts, "node pool", columns, func(ctx context.Context, cmd *cobra.Command, input string) (k8sv1.NodePool, error) {
		var p k8sv1.NodePool
		fields, err := k8sChanged(cmd, texts, bools)
		if err != nil {
			return p, err
		}
		if name, ok := fields["name"].(*string); ok && strings.TrimSpace(*name) == "" {
			return p, errmap.Usagef("--name must not be empty")
		}
		if tier, ok := fields["disk_performance_type"].(*string); ok {
			normalized, err := k8sDiskTier("disk-performance-type", *tier)
			if err != nil {
				return p, err
			}
			*tier = normalized
		}
		for _, choice := range []struct {
			flag    string
			allowed []string
		}{{"sync-source", syncSources}, {"cpu-performance-type", cpuTiers}} {
			if value, ok := fields[texts[choice.flag].field].(*string); ok && !slices.Contains(choice.allowed, *value) {
				return p, errmap.Usagef("--%s must be one of %s", choice.flag, strings.Join(choice.allowed, ", "))
			}
		}
		for flag, setting := range numbers {
			if !cmd.Flags().Changed(flag) {
				continue
			}
			v, err := cmd.Flags().GetUint64(flag)
			if err != nil {
				return p, err
			}
			switch flag {
			case "cpus":
				if v < minCPUs || v > maxCPUs {
					return p, errmap.Usagef("--cpus must be between %d and %d", minCPUs, maxCPUs)
				}
			case "memory":
				if v < minMemoryGiB || v > maxMemoryGiB {
					return p, errmap.Usagef("--memory must be between %d and %d GiB", minMemoryGiB, maxMemoryGiB)
				}
				v *= gibibyte
			case "disk":
				if v < minDiskGiB || v > maxDiskGiB {
					return p, errmap.Usagef("--disk must be between %d and %d GiB", minDiskGiB, maxDiskGiB)
				}
				v *= gibibyte
			}
			fields[setting.field] = &v
		}
		if len(fields) == 0 {
			return p, errmap.Usagef("nothing to update")
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return p, err
		}
		p, err = k8sReadNodePool(ctx, cmd, a, input)
		if err != nil {
			return p, err
		}
		if err := validateKubeconfigCluster(p.Identifier); err != nil {
			return p, err
		}
		if err := a.Update(ctx, &k8sPatch{id: p.Identifier, collection: "node_pool", fields: fields}); err != nil {
			return p, err
		}
		p = k8sv1.NodePool{Identifier: p.Identifier}
		if err := a.Get(ctx, &p); err != nil {
			return p, fmt.Errorf("update was applied, but reading it back failed: %w", err)
		}
		p.Cluster.KubeConfig = nil
		return p, nil
	})
	k8sSettingFlags(update, texts, bools)
	update.Example = "  anexia k8s node-pool update 0123456789abcdef0123456789abcdef --replicas 3"
	registerCompletion(update, "sync-source", command.CompleteValues(syncSources...))
	registerCompletion(update, "cpu-performance-type", command.CompleteValues(cpuTiers...))
	registerCompletion(update, "operating-system", command.CompleteValues("Flatcar Linux"))
	registerCompletion(update, "disk-performance-type", k8sDiskTierCompletion())
	for flag, setting := range numbers {
		update.Flags().Uint64(flag, 0, setting.help)
	}
	return update
}
