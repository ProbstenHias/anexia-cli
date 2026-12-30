package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"
	k8sv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newKubernetesClusterCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[k8sv1.Cluster]{
		{Name: "name", Value: func(c *k8sv1.Cluster) string { return c.Name }},
		{Name: "identifier", Value: func(c *k8sv1.Cluster) string { return c.Identifier }},
	}
	list := command.List(opts, "clusters", k8sListColumns(), func(ctx context.Context, cmd *cobra.Command, limit int) ([]k8sListItem, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[k8sv1.Cluster](a, &k8sv1.Cluster{}))
		return k8sListItems(items, func(c k8sv1.Cluster) k8sListItem { return k8sListItem{Name: c.Name, Identifier: c.Identifier} }), err
	})
	read := func(ctx context.Context, cmd *cobra.Command, input string) (k8sv1.Cluster, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return k8sv1.Cluster{}, err
		}
		return k8sReadCluster(ctx, cmd, a, input)
	}
	get := command.Get(opts, "cluster", columns, func(ctx context.Context, cmd *cobra.Command, input string) (k8sv1.Cluster, error) {
		c, err := read(ctx, cmd, input)
		c.KubeConfig = nil
		return c, err
	})
	var fill func(*k8sv1.Cluster) error
	create := command.Create(opts, "cluster", columns, func(ctx context.Context, cmd *cobra.Command) (k8sv1.Cluster, error) {
		var c k8sv1.Cluster
		if err := fill(&c); err != nil {
			return c, err
		}
		if err := k8sValidateWait(cmd); err != nil {
			return c, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return c, err
		}
		id, err := command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, c.Location.Identifier)
		if err != nil {
			return c, err
		}
		c.Location = corev1.Location{Identifier: id}
		if err := k8sResolvePrefixes(ctx, cmd, sdk.V1().Ipam().Prefixes(), &c); err != nil {
			return c, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return c, err
		}
		if err := a.Create(ctx, &c); err != nil {
			return c, err
		}
		createdID := c.Identifier
		if err := k8sWait(cmd, opts, "cluster creation", func(poll context.Context) (bool, error) {
			current := k8sv1.Cluster{Identifier: createdID}
			if err := a.Get(poll, &current); err != nil {
				return false, err
			}
			c = current
			if c.State.ID != "" && c.StateError() {
				return false, fmt.Errorf("cluster creation failed: %s", c.State.Text)
			}
			return c.StateOK(), nil
		}); err != nil {
			return c, fmt.Errorf("cluster was created with ID %s, but readiness could not be confirmed: %w", createdID, err)
		}
		c.KubeConfig = nil
		return c, nil
	})
	create.Example = "  anexia k8s cluster create --name storefront --location ANX04 --api-server-allowlist 192.0.2.0/24"
	fill = clusterCreateFlags(create.Flags())
	command.Required(create, "name", "api-server-allowlist")
	opts.requirePlacementLocation(create)
	command.WaitFlags(create)
	registerCompletion(create, "location", coreLocationCompletion(opts, true))
	registerCompletion(create, "internal-ipv4-prefix", kubernetesPrefixCompletion(opts, false))
	registerCompletion(create, "external-ipv4-prefix", kubernetesPrefixCompletion(opts, false))
	registerCompletion(create, "external-ipv6-prefix", kubernetesPrefixCompletion(opts, true))
	remove := command.Delete(opts, "cluster", true, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		c, err := read(ctx, cmd, input)
		return command.Identity{ID: c.Identifier, Name: c.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		c := k8sv1.Cluster{Identifier: id}
		if err := a.Destroy(ctx, &c); err != nil {
			return err
		}
		if wait, err := cmd.Flags().GetBool("wait"); err != nil || !wait {
			return err
		}
		return command.DeletionWaitError(k8sWait(cmd, opts, "cluster deletion", func(poll context.Context) (bool, error) {
			err := a.Get(poll, &c)
			if errmap.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}))
	})
	command.WaitFlags(remove)
	remove.PreRunE = func(cmd *cobra.Command, _ []string) error { return k8sValidateWait(cmd) }
	group := resource.Noun("cluster", "clusters", "Work with Kubernetes clusters", list, get, create, remove, newKubernetesClusterUpgradeCommand(opts), newK8sClusterSettings(opts, columns))
	completeK8sSelectors(group, kubernetesClusterCompletion(opts))
	return group
}

func k8sReadCluster(ctx context.Context, cmd *cobra.Command, a api.API, input string) (k8sv1.Cluster, error) {
	id, err := k8sClusterID(ctx, cmd, a, input)
	if err != nil {
		return k8sv1.Cluster{}, err
	}
	if err := validateKubeconfigCluster(id); err != nil {
		return k8sv1.Cluster{}, err
	}
	c := k8sv1.Cluster{Identifier: id}
	err = a.Get(ctx, &c)
	return c, err
}

func k8sClusterID(ctx context.Context, cmd *cobra.Command, a api.API, input string) (string, error) {
	return command.Resolve(ctx, "cluster", input, func(ctx context.Context) ([]command.Identity, error) {
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.LegacyPage[k8sv1.Cluster](a, &k8sv1.Cluster{}))
		identities := make([]command.Identity, 0, len(items))
		for i := range items {
			c := &items[i]
			identities = append(identities, command.Identity{ID: c.Identifier, Name: c.Name})
		}
		return identities, err
	})
}

func k8sValidateWait(cmd *cobra.Command) error {
	timeout, err := cmd.Flags().GetDuration("wait-timeout")
	if err != nil {
		return err
	}
	if timeout <= 0 {
		return errmap.Usagef("--wait-timeout must be greater than zero")
	}
	return nil
}

func k8sWait(cmd *cobra.Command, opts *globalOptions, what string, check func(context.Context) (bool, error)) error {
	wait, err := cmd.Flags().GetBool("wait")
	if err != nil {
		return err
	}
	if !wait {
		_, err = fmt.Fprintln(cmd.ErrOrStderr(), "started", what)
		return err
	}
	timeout, err := cmd.Flags().GetDuration("wait-timeout")
	if err != nil {
		return err
	}
	return command.Poll(cmd.Context(), cmd.ErrOrStderr(), what, timeout, 5*time.Second, func(poll context.Context) (bool, error) {
		ctx, cancel := opts.Context(poll)
		defer cancel()
		return check(ctx)
	})
}
