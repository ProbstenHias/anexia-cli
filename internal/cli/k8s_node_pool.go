package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	kubernetesv1 "go.anx.io/go-anxcloud/pkg/apis/kubernetes/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

const (
	gibibyte     = 1 << 30
	minCPUs      = 1
	maxCPUs      = 16
	minMemoryGiB = 2
	maxMemoryGiB = 64
	minDiskGiB   = 20
	maxDiskGiB   = 1600
)

func newKubernetesNodePoolCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[kubernetesv1.NodePool]{
		{Name: "name", Value: func(p *kubernetesv1.NodePool) string { return p.Name }},
		{Name: "identifier", Value: func(p *kubernetesv1.NodePool) string { return p.Identifier }},
	}
	var cluster string
	list := command.List(opts, "node pools", k8sListColumns(), func(ctx context.Context, cmd *cobra.Command, limit int) ([]k8sListItem, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		var filter kubernetesv1.NodePool
		if cmd.Flags().Changed("cluster") {
			id, err := k8sClusterID(ctx, cmd, a, cluster)
			if err != nil {
				return nil, err
			}
			filter.Cluster.Identifier = id
		}
		items, err := k8sNodePools(ctx, cmd, a, &filter, limit)
		return k8sListItems(items, func(p kubernetesv1.NodePool) k8sListItem { return k8sListItem{Name: p.Name, Identifier: p.Identifier} }), err
	})
	list.Flags().StringVar(&cluster, "cluster", "", "only list pools in this cluster (name or identifier)")
	read := func(ctx context.Context, cmd *cobra.Command, input string) (kubernetesv1.NodePool, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return kubernetesv1.NodePool{}, err
		}
		return k8sReadNodePool(ctx, cmd, a, input)
	}
	get := command.Get(opts, "node pool", columns, read)
	var fill func(*kubernetesv1.NodePool) error
	create := command.Create(opts, "node pool", columns, func(ctx context.Context, cmd *cobra.Command) (kubernetesv1.NodePool, error) {
		var p kubernetesv1.NodePool
		if err := fill(&p); err != nil {
			return p, err
		}
		if err := k8sValidateWait(cmd); err != nil {
			return p, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return p, err
		}
		id, err := k8sClusterID(ctx, cmd, a, p.Cluster.Identifier)
		if err != nil {
			return p, err
		}
		p.Cluster.Identifier = id
		if err := a.Create(ctx, &p); err != nil {
			return p, err
		}
		createdID := p.Identifier
		err = k8sWait(cmd, opts, "node pool creation", func(poll context.Context) (bool, error) {
			current := kubernetesv1.NodePool{Identifier: createdID}
			if err := a.Get(poll, &current); err != nil {
				return false, err
			}
			p = current
			if p.State.ID != "" && p.StateError() {
				return false, fmt.Errorf("node pool creation failed: %s", p.State.Text)
			}
			return p.StateOK(), nil
		})
		if err != nil {
			return p, fmt.Errorf("node pool was created with ID %s, but readiness could not be confirmed: %w", createdID, err)
		}
		p.Cluster.KubeConfig = nil
		return p, nil
	})
	create.Example = "  anexia k8s node-pool create --cluster 0123456789abcdef0123456789abcdef --name workers --cpus 2 --memory 4 --disk 40 --replicas 2"
	fill = nodePoolCreateFlags(create.Flags())
	command.Required(create, "name", "cluster", "cpus", "memory", "disk")
	command.WaitFlags(create)
	clusterComplete := kubernetesClusterCompletion(opts)
	registerCompletion(list, "cluster", clusterComplete)
	registerCompletion(create, "cluster", clusterComplete)
	remove := command.Delete(opts, "node pool", true, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		p, err := read(ctx, cmd, input)
		return command.Identity{ID: p.Identifier, Name: p.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		p := kubernetesv1.NodePool{Identifier: id}
		if err := a.Destroy(ctx, &p); err != nil {
			return err
		}
		if wait, err := cmd.Flags().GetBool("wait"); err != nil || !wait {
			return err
		}
		return command.DeletionWaitError(k8sWait(cmd, opts, "node pool deletion", func(poll context.Context) (bool, error) {
			err := a.Get(poll, &p)
			if errmap.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}))
	})
	command.WaitFlags(remove)
	remove.PreRunE = func(cmd *cobra.Command, _ []string) error { return k8sValidateWait(cmd) }
	group := resource.Noun("node-pool", "node-pools", "Work with Kubernetes node pools", list, get, create, remove, newK8sNodePoolUpdate(opts, columns), newK8sNodePoolChild(opts, "disk"), newK8sNodePoolChild(opts, "network"))
	completeK8sSelectors(group, kubernetesNodePoolCompletion(opts))
	return group
}

func k8sNodePools(ctx context.Context, cmd *cobra.Command, a api.API, filter *kubernetesv1.NodePool, limit int) ([]kubernetesv1.NodePool, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[kubernetesv1.NodePool](a, filter))
	for i := range items {
		items[i].Cluster.KubeConfig = nil
	}
	return items, err
}

func k8sReadNodePool(ctx context.Context, cmd *cobra.Command, a api.API, input string) (kubernetesv1.NodePool, error) {
	id, err := k8sNodePoolID(ctx, cmd, a, input)
	if err != nil {
		return kubernetesv1.NodePool{}, err
	}
	if err := validateKubeconfigCluster(id); err != nil {
		return kubernetesv1.NodePool{}, err
	}
	p := kubernetesv1.NodePool{Identifier: id}
	err = a.Get(ctx, &p)
	p.Cluster.KubeConfig = nil
	return p, err
}

func k8sNodePoolID(ctx context.Context, cmd *cobra.Command, a api.API, input string) (string, error) {
	return command.Resolve(ctx, "node pool", input, func(ctx context.Context) ([]command.Identity, error) {
		items, err := k8sNodePools(ctx, cmd, a, &kubernetesv1.NodePool{}, 0)
		ids := make([]command.Identity, 0, len(items))
		for i := range items {
			p := &items[i]
			ids = append(ids, command.Identity{ID: p.Identifier, Name: p.Name})
		}
		return ids, err
	})
}

// nodePoolCreateFlags validates human-sized resource values and converts them
// to the byte representation required by the Engine.
func nodePoolCreateFlags(flags *pflag.FlagSet) func(*kubernetesv1.NodePool) error {
	name := flags.String("name", "", "node pool name")
	cluster := flags.String("cluster", "", "cluster name or identifier")
	cpus := flags.Int("cpus", 0, "CPU cores per node")
	memory := flags.Int("memory", 0, "memory per node in GiB")
	disk := flags.Int("disk", 0, "disk per node in GiB")
	replicas := flags.Int("replicas", 0, "number of node replicas")

	return func(nodePool *kubernetesv1.NodePool) error {
		if *name == "" {
			return errmap.Usagef("--name is required")
		}
		if *cluster == "" {
			return errmap.Usagef("--cluster is required")
		}
		if *cpus < minCPUs || *cpus > maxCPUs {
			return errmap.Usagef("--cpus must be between %d and %d", minCPUs, maxCPUs)
		}
		if *memory < minMemoryGiB || *memory > maxMemoryGiB {
			return errmap.Usagef("--memory must be between %d and %d", minMemoryGiB, maxMemoryGiB)
		}
		if *disk < minDiskGiB || *disk > maxDiskGiB {
			return errmap.Usagef("--disk must be between %d and %d", minDiskGiB, maxDiskGiB)
		}

		nodePool.Name = *name
		nodePool.Cluster.Identifier = *cluster
		nodePool.CPUs = *cpus
		nodePool.Memory = *memory * gibibyte
		nodePool.DiskSize = *disk * gibibyte
		if *replicas < 0 {
			return errmap.Usagef("--replicas must not be negative")
		}
		if flags.Changed("replicas") {
			nodePool.Replicas = new(*replicas)
		}
		return nil
	}
}
