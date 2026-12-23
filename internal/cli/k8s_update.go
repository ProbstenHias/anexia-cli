package cli

import (
	"context"
	"net/http"
	"net/url"
	"strings"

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
	texts := map[string]string{"name": "name", "api-server-allowlist": "apiserver_allowlist", "maintenance-window-start": "maintenance_window_start_time", "maintenance-window-duration": "maintenance_window_duration"}
	bools := map[string]string{"enable-autoscaling": "autoscaling", "enable-persistent-storage": "enable_persistent_storage"}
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
		err = a.Get(ctx, &c)
		c.KubeConfig = nil
		return c, err
	})
	k8sSettingFlags(update, texts, bools)
	return update
}

func k8sSettingFlags(cmd *cobra.Command, texts, bools map[string]string) {
	for flag := range texts {
		cmd.Flags().String(flag, "", strings.ReplaceAll(flag, "-", " "))
	}
	for flag := range bools {
		cmd.Flags().Bool(flag, false, strings.ReplaceAll(flag, "-", " "))
	}
}

func k8sChanged(cmd *cobra.Command, texts, bools map[string]string) (map[string]any, error) {
	fields := make(map[string]any)
	for flag, field := range texts {
		if cmd.Flags().Changed(flag) {
			v, err := cmd.Flags().GetString(flag)
			if err != nil {
				return nil, err
			}
			fields[field] = &v
		}
	}
	for flag, field := range bools {
		if cmd.Flags().Changed(flag) {
			v, err := cmd.Flags().GetBool(flag)
			if err != nil {
				return nil, err
			}
			fields[field] = &v
		}
	}
	return fields, nil
}

func newK8sNodePoolUpdate(opts *globalOptions, columns []resource.Column[k8sv1.NodePool]) *cobra.Command {
	texts := map[string]string{
		"name": "name", "sync-source": "syncsource", "cpu-performance-type": "cpu_performance_type", "operating-system": "operating_system", "disk-performance-type": "disk_performance_type",
		"dns-ipv4-primary": "dns_v4_1", "dns-ipv4-secondary": "dns_v4_2", "dns-ipv6-primary": "dns_v6_1", "dns-ipv6-secondary": "dns_v6_2",
		"taints": "taints", "labels": "labels", "annotations": "annotations", "ssh-public-keys": "sshpubkeys",
	}
	bools := map[string]string{"autoscaler-enabled": "autoscaler_enabled", "dns-override-ipv4": "dns_override_ipv4", "dns-override-ipv6": "dns_override_ipv6"}
	numbers := map[string]string{"replicas": "replicas", "cpus": "cpus", "memory": "memory", "disk": "disk_size", "autoscaler-min-nodes": "autoscaler_min_nodes", "autoscaler-max-nodes": "autoscaler_max_nodes"}
	update := command.Update(opts, "node pool", columns, func(ctx context.Context, cmd *cobra.Command, input string) (k8sv1.NodePool, error) {
		var p k8sv1.NodePool
		fields, err := k8sChanged(cmd, texts, bools)
		if err != nil {
			return p, err
		}
		if name, ok := fields["name"].(*string); ok && strings.TrimSpace(*name) == "" {
			return p, errmap.Usagef("--name must not be empty")
		}
		for flag, field := range numbers {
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
			fields[field] = &v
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
		err = a.Get(ctx, &p)
		p.Cluster.KubeConfig = nil
		return p, err
	})
	k8sSettingFlags(update, texts, bools)
	for flag := range numbers {
		help := strings.ReplaceAll(flag, "-", " ")
		if flag == "memory" || flag == "disk" {
			help += " in GiB per node"
		}
		update.Flags().Uint64(flag, 0, help)
	}
	return update
}
