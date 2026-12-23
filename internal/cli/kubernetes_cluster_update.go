package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api/types"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

// clusterVersionUpdate is the sparse v2 update of a cluster. go-anxcloud only
// models the v1 cluster, whose update sends the whole object back.
type clusterVersionUpdate struct {
	Identifier string `json:"identifier" anxcloud:"identifier"`

	version string
}

// GetIdentifier returns the cluster identifier.
func (u *clusterVersionUpdate) GetIdentifier(context.Context) (string, error) {
	return u.Identifier, nil
}

// EndpointURL returns the v2 cluster collection.
func (*clusterVersionUpdate) EndpointURL(context.Context) (*url.URL, error) {
	return url.Parse("/api/kubernetes/v2/cluster")
}

// FilterAPIRequestBody sends the version alone, so no other setting can change.
func (u *clusterVersionUpdate) FilterAPIRequestBody(context.Context) (any, error) {
	return map[string]string{"version": u.version}, nil
}

// FilterAPIRequest turns the generic client's PUT into the PATCH v2 expects.
func (*clusterVersionUpdate) FilterAPIRequest(_ context.Context, req *http.Request) (*http.Request, error) {
	req.Method = http.MethodPatch
	return req, nil
}

// newKubernetesClusterUpdateCommand changes the Kubernetes version. It confirms
// first, because the Engine replaces nodes and Kubernetes has no downgrade.
func newKubernetesClusterUpdateCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Trigger an update of the Kubernetes version of a cluster",
		Long:  "Trigger an update of the Kubernetes version of a cluster. The command returns once the Engine accepts the update and does not wait for the rollout. The Engine reports the target version right away, so check the rollout with \"kubectl get nodes\".",
		Args:  cobra.ExactArgs(1),
	}
	version := cmd.Flags().String("version", "", "target Kubernetes minor version, for example 1.35")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := resource.ValidateIdentifier("cluster", args[0]); err != nil {
			return err
		}
		if *version == "" {
			return errmap.Usagef("--version is required")
		}
		apiClient, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}

		cluster, err := readCluster(cmd.Context(), opts, apiClient, args[0])
		if err != nil {
			return err
		}
		if cluster.Version == *version {
			return errmap.Usagef("cluster %q already has version %s", cluster.Name, *version)
		}
		question := fmt.Sprintf("update cluster %q from Kubernetes %s to %s", cluster.Name, cluster.Version, *version)
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return err
		}

		// A fresh deadline, so time spent at the prompt does not count.
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		update := clusterVersionUpdate{Identifier: args[0], version: *version}
		if err := apiClient.Update(ctx, &update); err != nil {
			return opts.Fail(fmt.Errorf("updating cluster %q: %w", args[0], err))
		}

		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "triggered update of cluster %q from Kubernetes %s to %s, the rollout runs in the background\n", cluster.Name, cluster.Version, *version); err != nil {
			return fmt.Errorf("writing status: %w", err)
		}
		return nil
	}
	return cmd
}

// readCluster fetches one cluster under its own deadline.
func readCluster(ctx context.Context, opts *globalOptions, apiClient types.API, id string) (*kubernetesv1.Cluster, error) {
	ctx, cancel := opts.Context(ctx)
	defer cancel()
	cluster := &kubernetesv1.Cluster{Identifier: id}
	if err := apiClient.Get(ctx, cluster); err != nil {
		return nil, opts.Fail(fmt.Errorf("reading cluster %q: %w", id, err))
	}
	return cluster, nil
}
