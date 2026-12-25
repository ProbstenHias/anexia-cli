package cli

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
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

// newKubernetesClusterCommand exposes the lifecycle supported by the library.
// Update is hand-written, because go-anxcloud does not model the v2 endpoint.
func newKubernetesClusterCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Command(opts, resource.Spec[kubernetesv1.Cluster, *kubernetesv1.Cluster]{
		Noun:   "cluster",
		Short:  "Work with Kubernetes clusters",
		List:   true,
		Get:    true,
		Delete: true,
		Identify: func(cluster *kubernetesv1.Cluster, identifier string) {
			cluster.Identifier = identifier
		},
		CreatePayload: clusterCreateFlags,
		Columns: []resource.Column[kubernetesv1.Cluster]{
			{Name: "identifier", Value: func(cluster *kubernetesv1.Cluster) string { return cluster.Identifier }},
			{Name: "name", Value: func(cluster *kubernetesv1.Cluster) string { return cluster.Name }},
		},
	})
	for _, sub := range cmd.Commands() {
		if sub.Name() == "create" {
			opts.resolveClusterPlacement(sub)
			opts.requirePlacementLocation(sub)
			break
		}
	}
	cmd.AddCommand(newKubernetesClusterUpdateCommand(opts))
	for _, child := range cmd.Commands() {
		if child.Name() == "create" {
			child.Example = "  anexia k8s cluster create --name storefront --location ANX04"
			registerCompletion(child, "location", coreLocationCompletion(opts, true))
			for _, flag := range []string{"internal-ipv4-prefix", "external-ipv4-prefix", "external-ipv6-prefix"} {
				registerCompletion(child, flag, kubernetesPrefixCompletion(opts, strings.Contains(flag, "ipv6")))
			}
		} else if child.Name() != "list" {
			child.ValidArgsFunction = firstCompletion(kubernetesClusterCompletion(opts))
		}
	}
	return cmd
}

func (g *globalOptions) resolveClusterPlacement(cmd *cobra.Command) {
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		if flags.Lookup("name").Value.String() == "" {
			return run(cmd, args)
		}
		sdk, err := g.SDK(flags)
		if err != nil {
			return err
		}
		ctx, cancel := g.Context(cmd.Context())
		defer cancel()
		id, err := command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, flags.Lookup("location").Value.String())
		if err != nil {
			return g.Fail(err)
		}
		if err := flags.Set("location", id); err != nil {
			return err
		}
		return run(cmd, args)
	}
}

// clusterCreateFlags builds the cluster payload and leaves omitted boolean
// settings unset so the Engine can apply its own defaults.
func clusterCreateFlags(flags *pflag.FlagSet) func(*kubernetesv1.Cluster) error {
	name := flags.String("name", "", "cluster name")
	location := flags.String("location", "", "location name, code or identifier where the cluster is created")
	version := flags.String("version", "", "Kubernetes version, empty uses the Engine default")
	needsServiceVMs := flags.Bool("needs-service-vms", false, "create Service VMs")
	natGateways := flags.Bool("enable-nat-gateways", false, "enable NAT gateways")
	lbaas := flags.Bool("enable-lbaas", false, "enable LBaaS")
	autoscaling := flags.Bool("enable-autoscaling", false, "enable autoscaling")
	internalPrefix := flags.String("internal-ipv4-prefix", "", "existing prefix identifier; turns off automatic management of this prefix")
	externalPrefix := flags.String("external-ipv4-prefix", "", "existing prefix identifier; turns off automatic management of this prefix")
	externalIPv6Prefix := flags.String("external-ipv6-prefix", "", "existing prefix identifier; turns off automatic management of this prefix")
	allowlist := flags.String("api-server-allowlist", "", "space-separated CIDRs allowed to access the API server")

	return func(cluster *kubernetesv1.Cluster) error {
		if *name == "" {
			return errmap.Usagef("--name is required")
		}
		if *location == "" {
			return errmap.Usagef("--location is required")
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
		if *internalPrefix != "" {
			cluster.InternalIPv4Prefix = &common.PartialResource{Identifier: *internalPrefix}
			cluster.ManageInternalIPv4Prefix = new(false)
		}
		if *externalPrefix != "" {
			cluster.ExternalIPv4Prefix = &common.PartialResource{Identifier: *externalPrefix}
			cluster.ManageExternalIPv4Prefix = new(false)
		}
		if *externalIPv6Prefix != "" {
			cluster.ExternalIPv6Prefix = &common.PartialResource{Identifier: *externalIPv6Prefix}
			cluster.ManageExternalIPv6Prefix = new(false)
		}
		return nil
	}
}

// newKubernetesKubeconfigCommand adds the document operations under a cluster.
func newKubernetesKubeconfigCommand(opts *globalOptions) *cobra.Command {
	return resource.Noun("kubeconfig", "kubeconfigs", "Manage the kubeconfig of a cluster",
		newKubernetesKubeconfigGetCommand(opts),
		newKubernetesKubeconfigDeleteCommand(opts),
	)
}

// newKubernetesKubeconfigGetCommand prints the document verbatim after the
// library requests and polls for it when the cluster has none.
func newKubernetesKubeconfigGetCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "get <cluster-id>",
		ValidArgsFunction: firstCompletion(kubernetesClusterCompletion(opts)),
		Short:             "Get a cluster kubeconfig",
		Long:              "Get a cluster kubeconfig. This triggers the Engine's request-kubeconfig rule and polls until the kubeconfig appears, bounded by --timeout.",
		Args:              cobra.ExactArgs(1),
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validateKubeconfigCluster(args[0]); err != nil {
			return err
		}
		apiClient, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		// The library polls without a limit of its own.
		ctx, cancelPoll := context.WithTimeout(ctx, opts.timeout)
		defer cancelPoll()
		config, err := kubernetesv1.GetKubeConfig(ctx, apiClient, args[0])
		if err != nil {
			return opts.Fail(fmt.Errorf("reading kubeconfig of cluster %q: %w", args[0], err))
		}
		if _, err := io.WriteString(cmd.OutOrStdout(), config); err != nil {
			return fmt.Errorf("writing kubeconfig: %w", err)
		}
		return nil
	}
	cmd.Example = "  anexia k8s kubeconfig get 0123456789abcdef0123456789abcdef"
	return cmd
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

// newKubernetesKubeconfigDeleteCommand confirms before firing the remove rule.
func newKubernetesKubeconfigDeleteCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "delete <cluster-id>",
		ValidArgsFunction: firstCompletion(kubernetesClusterCompletion(opts)),
		Aliases:           []string{"destroy"},
		Short:             "Delete a cluster kubeconfig",
		Args:              cobra.ExactArgs(1),
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validateKubeconfigCluster(args[0]); err != nil {
			return err
		}
		question := fmt.Sprintf("delete kubeconfig of cluster %q", args[0])
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return err
		}
		apiClient, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		if err := kubernetesv1.RemoveKubeConfig(ctx, apiClient, args[0]); err != nil {
			return opts.Fail(fmt.Errorf("deleting kubeconfig of cluster %q: %w", args[0], err))
		}
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "deleted kubeconfig of cluster %s\n", args[0]); err != nil {
			return fmt.Errorf("writing status: %w", err)
		}
		return nil
	}
	return cmd
}

func kubernetesClusterCompletion(opts *globalOptions) cobra.CompletionFunc {
	return kubernetesCompletion(opts, &kubernetesv1.Cluster{}, func(item kubernetesv1.Cluster) command.Identity {
		return command.Identity{ID: item.Identifier, Name: item.Name, CompleteID: true}
	})
}

func kubernetesCompletion[T any, P storageObject[T]](opts *globalOptions, filter P, identity func(T) command.Identity) cobra.CompletionFunc {
	return storageCompletion(opts, filter, func(item *T) command.Identity { return identity(*item) })
}
