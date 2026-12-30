package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	sdkK8s "github.com/anexia/go-anxsdk/v2/kubernetes"
	"github.com/spf13/cobra"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
)

// clusterVersionBump triggers the Engine's "Bump Kubernetes to next minor
// version" rule, which go-anxcloud does not model. Changing the version field
// of a cluster does not start an upgrade.
type clusterVersionBump struct {
	Cluster string `json:"-" anxcloud:"identifier"`
}

// GetIdentifier returns the cluster identifier.
func (b *clusterVersionBump) GetIdentifier(context.Context) (string, error) {
	return b.Cluster, nil
}

// EndpointURL returns the trigger of the rule.
func (b *clusterVersionBump) EndpointURL(context.Context) (*url.URL, error) {
	return url.Parse("/api/kubernetes/v2/cluster/" + b.Cluster + "/trigger/bump_kubernetes_minor_version")
}

// FilterAPIRequest drops the body, because the trigger takes none.
func (*clusterVersionBump) FilterAPIRequest(_ context.Context, req *http.Request) (*http.Request, error) {
	req.Body = nil
	req.ContentLength = 0
	return req, nil
}

// newKubernetesClusterUpgradeCommand moves a cluster to the next Kubernetes
// minor version. It confirms first, because Kubernetes has no downgrade.
func newKubernetesClusterUpgradeCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upgrade <name-or-id>",
		Short: "Trigger the upgrade of a cluster to the next Kubernetes minor version",
		Long:  "Trigger the upgrade of a cluster to the next Kubernetes minor version. The Engine picks the version. Use --wait to wait for the rollout.",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Example = "  # Trigger the next Kubernetes minor version without waiting for the rollout.\n  anexia k8s cluster upgrade 0123456789abcdef0123456789abcdef"
	wait, _ := command.WaitFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := k8sValidateWait(cmd); err != nil {
			return err
		}
		apiClient, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}

		readCtx, cancelRead := opts.Context(cmd.Context())
		cluster, err := k8sReadCluster(readCtx, cmd, apiClient, args[0])
		cancelRead()
		if err != nil {
			return opts.Fail(fmt.Errorf("reading cluster %q: %w", args[0], err))
		}
		if err := validateKubeconfigCluster(cluster.Identifier); err != nil {
			return err
		}
		question := fmt.Sprintf("upgrade cluster %s from Kubernetes %s to the next minor version", command.Identity{ID: cluster.Identifier, Name: cluster.Name}, cluster.Version)
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return err
		}

		// A fresh deadline, so time spent at the prompt does not count.
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		if err := apiClient.Create(ctx, &clusterVersionBump{Cluster: cluster.Identifier}); err != nil {
			return opts.Fail(fmt.Errorf("upgrading cluster %q: %w", args[0], err))
		}
		if *wait {
			if err := k8sWait(cmd, opts, "cluster upgrade", func(poll context.Context) (bool, error) {
				c := kubernetesv1.Cluster{Identifier: cluster.Identifier}
				if err := apiClient.Get(poll, &c); err != nil {
					return false, err
				}
				switch sdkK8s.ClusterState(c.State.ID) {
				case sdkK8s.ClusterStateError:
					return false, fmt.Errorf("cluster upgrade failed: %s", c.State.Text)
				case sdkK8s.ClusterStateOk:
					return c.Version != "" && c.Version != cluster.Version, nil
				default:
					return false, nil
				}
			}); err != nil {
				return opts.Fail(fmt.Errorf("upgrade of cluster %q from Kubernetes %s was started, but completion could not be confirmed: %w", cluster.Name, cluster.Version, err))
			}
			_, err := fmt.Fprintf(cmd.ErrOrStderr(), "upgraded cluster %q\n", cluster.Name)
			return err
		}
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "started upgrade of cluster %q from Kubernetes %s to the next minor version\n", cluster.Name, cluster.Version); err != nil {
			return fmt.Errorf("writing status: %w", err)
		}
		return nil
	}
	return cmd
}
