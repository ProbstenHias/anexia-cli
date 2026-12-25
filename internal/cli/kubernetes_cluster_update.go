package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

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

// newKubernetesClusterUpdateCommand moves a cluster to the next Kubernetes
// minor version. It confirms first, because Kubernetes has no downgrade.
func newKubernetesClusterUpdateCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Trigger the update of a cluster to the next Kubernetes minor version",
		Long:  "Trigger the update of a cluster to the next Kubernetes minor version. The Engine picks the version. The command returns once the Engine accepts the update and does not wait for the rollout. Check the rollout with \"kubectl version\" and \"kubectl get nodes\".",
		Args:  cobra.ExactArgs(1),
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validateKubeconfigCluster(args[0]); err != nil {
			return err
		}
		apiClient, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}

		readCtx, cancelRead := opts.Context(cmd.Context())
		defer cancelRead()
		cluster := kubernetesv1.Cluster{Identifier: args[0]}
		if err := apiClient.Get(readCtx, &cluster); err != nil {
			return opts.Fail(fmt.Errorf("reading cluster %q: %w", args[0], err))
		}
		question := fmt.Sprintf("update cluster %q from Kubernetes %s to the next minor version", cluster.Name, cluster.Version)
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return err
		}

		// A fresh deadline, so time spent at the prompt does not count.
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		if err := apiClient.Create(ctx, &clusterVersionBump{Cluster: args[0]}); err != nil {
			return opts.Fail(fmt.Errorf("updating cluster %q: %w", args[0], err))
		}
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "triggered update of cluster %q from Kubernetes %s to the next minor version\n", cluster.Name, cluster.Version); err != nil {
			return fmt.Errorf("writing status: %w", err)
		}
		return nil
	}
	cmd.Example = "  # Trigger the next Kubernetes minor version without waiting for the rollout.\n  anexia k8s cluster update 0123456789abcdef0123456789abcdef"
	return cmd
}
