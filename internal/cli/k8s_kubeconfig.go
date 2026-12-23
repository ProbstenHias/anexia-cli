package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	sdkK8s "github.com/anexia/go-anxsdk/v2/kubernetes"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newKubernetesKubeconfigCommand(opts *globalOptions) *cobra.Command {
	get := &cobra.Command{Use: "get <name-or-id>", Short: "Get a cluster kubeconfig", Args: cobra.ExactArgs(1)}
	timeout := get.Flags().Duration("wait-timeout", 15*time.Minute, "maximum time to wait for the kubeconfig")
	get.RunE = func(cmd *cobra.Command, args []string) error {
		if err := k8sValidateWait(cmd); err != nil {
			return err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		clusters := sdk.V2().Kubernetes().Clusters()
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		id, err := k8sSDKClusterID(ctx, cmd, clusters, args[0])
		if err != nil {
			return opts.Fail(fmt.Errorf("resolving cluster: %w", err))
		}
		item, err := clusters.Get(ctx, id)
		if err != nil {
			return opts.Fail(fmt.Errorf("reading kubeconfig: %w", err))
		}
		if item.Kubeconfig == "" {
			if err := clusters.RequestKubeconfig(ctx, id); err != nil {
				return opts.Fail(fmt.Errorf("requesting kubeconfig: %w", err))
			}
			err = command.Poll(cmd.Context(), cmd.ErrOrStderr(), "kubeconfig", *timeout, 5*time.Second, func(poll context.Context) (bool, error) {
				req, cancel := opts.Context(poll)
				defer cancel()
				var err error
				item, err = clusters.Get(req, id)
				return item.Kubeconfig != "", err
			})
			if err != nil {
				return opts.Fail(fmt.Errorf("reading kubeconfig: %w", err))
			}
		}
		if _, err := io.WriteString(cmd.OutOrStdout(), item.Kubeconfig); err != nil {
			return fmt.Errorf("writing kubeconfig: %w", err)
		}
		return nil
	}
	return resource.Noun("kubeconfig", "kubeconfigs", "Manage cluster kubeconfigs", get,
		k8sKubeconfigTrigger(opts, "rotate", sdkK8s.ClustersAPI.RotateKubeconfig),
		k8sKubeconfigTrigger(opts, "delete", sdkK8s.ClustersAPI.RemoveKubeconfig))
}

func k8sSDKClusterID(ctx context.Context, cmd *cobra.Command, clusters sdkK8s.ClustersAPI, input string) (string, error) {
	id, err := command.Resolve(ctx, "cluster", input, func(ctx context.Context) ([]command.Identity, error) {
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(clusters.ListPageFetcher(sdkK8s.ClusterListParams{})))
		ids := make([]command.Identity, 0, len(items))
		for _, item := range items {
			ids = append(ids, command.Identity{ID: item.Identifier, Name: item.Name})
		}
		return ids, err
	})
	if err != nil {
		return "", err
	}
	return command.PathID("cluster", id)
}

func k8sKubeconfigTrigger(opts *globalOptions, verb string, trigger func(sdkK8s.ClustersAPI, context.Context, string) error) *cobra.Command {
	return &cobra.Command{Use: verb + " <name-or-id>", Short: strings.ToUpper(verb[:1]) + verb[1:] + " a cluster kubeconfig", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		clusters := sdk.V2().Kubernetes().Clusters()
		ctx, cancel := opts.Context(cmd.Context())
		id, err := k8sSDKClusterID(ctx, cmd, clusters, args[0])
		if err != nil {
			cancel()
			return opts.Fail(err)
		}
		c, err := clusters.Get(ctx, id)
		cancel()
		if err != nil {
			return opts.Fail(err)
		}
		item := command.Identity{ID: c.Identifier, Name: c.Name}
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("%s kubeconfig of cluster %s", verb, item), opts.AssumeYes()); err != nil {
			return err
		}
		ctx, cancel = opts.Context(cmd.Context())
		defer cancel()
		if err := trigger(clusters, ctx, id); err != nil {
			return opts.Fail(fmt.Errorf("could not %s kubeconfig: %w", verb, err))
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "started kubeconfig %s for cluster %s\n", verb, item)
		return err
	}}
}
