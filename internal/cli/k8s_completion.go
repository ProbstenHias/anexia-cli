package cli

import (
	"context"

	sdkK8s "github.com/anexia/go-anxsdk/v2/kubernetes"
	"github.com/spf13/cobra"
	k8sv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
)

func completeK8sSelectors(group *cobra.Command, complete cobra.CompletionFunc) {
	for _, cmd := range group.Commands() {
		switch cmd.Name() {
		case "get", "update", "delete", "upgrade", "rotate":
			cmd.ValidArgsFunction = firstCompletion(complete)
		}
	}
}

func kubernetesClusterCompletion(opts *globalOptions) cobra.CompletionFunc {
	return storageCompletion(opts, &k8sv1.Cluster{}, func(item *k8sv1.Cluster) command.Identity {
		return command.Identity{ID: item.Identifier, Name: item.Name}
	})
}

func kubernetesSDKClusterCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return k8sSDKClusterIdentities(ctx, cmd, sdk.V2().Kubernetes().Clusters())
	})
}

func kubernetesNodePoolCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		var filter k8sv1.NodePool
		if cmd.Flags().Changed("cluster") {
			cluster, err := cmd.Flags().GetString("cluster")
			if err != nil {
				return nil, err
			}
			id, err := k8sClusterID(ctx, cmd, a, cluster)
			if err != nil {
				return nil, err
			}
			filter.Cluster.Identifier = id
		}
		return storageIdentities(ctx, cmd, a, &filter, func(item *k8sv1.NodePool) command.Identity {
			return command.Identity{ID: item.Identifier, Name: item.Name}
		})
	})
}

func k8sChildIdentities(items []k8sChildData) []command.Identity {
	ids := make([]command.Identity, 0, len(items))
	for _, item := range items {
		ids = append(ids, command.Identity{ID: item.text("identifier"), Name: item.text("name")})
	}
	return ids
}

func k8sDiskTierCompletion() cobra.CompletionFunc {
	return command.CompleteValues("STD1", "STD2", "STD3", "STD4", "STD5", "ENT1", "ENT2", "ENT3", "ENT4", "ENT5", "ENT6")
}

func k8sSDKClusterIdentities(ctx context.Context, cmd *cobra.Command, clusters sdkK8s.ClustersAPI) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(clusters.ListPageFetcher(sdkK8s.ClusterListParams{})))
	ids := make([]command.Identity, 0, len(items))
	for _, item := range items {
		ids = append(ids, command.Identity{ID: item.Identifier, Name: item.Name})
	}
	return ids, err
}
