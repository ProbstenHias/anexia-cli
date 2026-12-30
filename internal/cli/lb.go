package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLBCommand(opts *globalOptions) *cobra.Command {
	createExamples := map[string]string{
		"load-balancer": "--name edge --address 192.0.2.10",
		"backend":       "--name app --mode http --load-balancer 0123456789abcdef0123456789abcdef",
		"server":        "--name app-1 --address 192.0.2.20 --port 8080 --backend 0123456789abcdef0123456789abcdef",
		"frontend":      "--name public --mode http --load-balancer 0123456789abcdef0123456789abcdef",
		"bind":          "--name https --address 192.0.2.10 --port 443 --frontend 0123456789abcdef0123456789abcdef",
		"acl":           "--name allow-office --index 0 --criterion src --value 192.0.2.0/24 --frontend 0123456789abcdef0123456789abcdef",
		"rule":          "--name deny-traffic --index 0 --type connection --action deny --frontend 0123456789abcdef0123456789abcdef",
	}
	group := resource.Group("lb", "Load balancing",
		newLBLoadBalancerCommand(opts), newLBBackendCommand(opts), newLBServerCommand(opts), newLBFrontendCommand(opts), newLBBindCommand(opts),
		newLBACLCommand(opts), newLBRuleCommand(opts), newLBMapCommand(opts), newLBCertificateCommand(opts), newLBSwitchingRuleCommand(opts))
	registerLBFlagCompletions(group)
	for _, noun := range group.Commands() {
		for _, verb := range noun.Commands() {
			switch verb.Name() {
			case "create":
				verb.Example = "  anexia lb " + noun.Name() + " create " + createExamples[noun.Name()]
			case "update":
				verb.Example = "  anexia lb " + noun.Name() + " update 0123456789abcdef0123456789abcdef --name renamed"
			}
		}
	}
	return group
}

type lbObject[T any] interface {
	*T
	types.IdentifiedObject
	types.FilterObject
}

type lbSpec[T any] struct {
	noun, plural string
	identity     func(*T) command.Identity
	identify     func(*T, string)
	filter       func(context.Context, *cobra.Command, *T) error
	parent       string
	otherParent  string
	columns      []resource.Column[T]
	complete     func(*cobra.Command, func(context.Context, *cobra.Command, string) (T, error))
}

type lbPayload[T any] func(context.Context, *cobra.Command, *T) error

func lbCRUD[T any, P lbObject[T]](opts *globalOptions, spec lbSpec[T], flags func(*cobra.Command, bool) lbPayload[T]) *cobra.Command {
	list := func(ctx context.Context, cmd *cobra.Command, limit int) ([]T, error) {
		var filter T
		if spec.filter != nil {
			if err := spec.filter(ctx, cmd, &filter); err != nil {
				return nil, err
			}
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[T](a, P(&filter)))
	}
	identities := func(ctx context.Context, cmd *cobra.Command) ([]command.Identity, error) {
		items, err := list(ctx, cmd, 0)
		return lbIdentities(items, spec.identity), err
	}
	get := func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		var item T
		scoped := false
		for _, parent := range []string{spec.parent, spec.otherParent} {
			if cmd.Flags().Changed(parent) {
				scoped = true
				value, err := cmd.Flags().GetString(parent)
				if err != nil {
					return item, err
				}
				if strings.TrimSpace(value) == "" {
					return item, errmap.Usagef("--%s must not be empty", parent)
				}
			}
		}
		if spec.otherParent != "" && cmd.Flags().Changed(spec.parent) && cmd.Flags().Changed(spec.otherParent) {
			return item, errmap.Usagef("choose either --%s or --%s", spec.parent, spec.otherParent)
		}
		id, err := command.Resolve(ctx, spec.noun, input, func(ctx context.Context) ([]command.Identity, error) {
			return identities(ctx, cmd)
		})
		if err != nil {
			return item, err
		}
		if scoped && common.IsEngineIdentifier(input) {
			matches, err := identities(ctx, cmd)
			if err != nil {
				return item, err
			}
			if !slices.ContainsFunc(matches, func(match command.Identity) bool { return strings.EqualFold(match.ID, id) }) {
				return item, fmt.Errorf("%s %q not found under the selected parent: %w", spec.noun, id, api.ErrNotFound)
			}
		}
		if _, err := command.PathID(spec.noun, id); err != nil {
			return item, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		spec.identify(&item, id)
		err = a.Get(ctx, P(&item))
		return item, err
	}
	detailColumns := lbDetailColumns(spec.columns)
	var createPayload, updatePayload lbPayload[T]
	create := command.Create(opts, spec.noun, detailColumns, func(ctx context.Context, cmd *cobra.Command) (lbResult[T], error) {
		var item T
		if err := lbValidateWait(cmd); err != nil {
			return lbResult[T]{}, err
		}
		if err := createPayload(ctx, cmd, &item); err != nil {
			return lbResult[T]{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return lbResult[T]{}, err
		}
		if err := a.Create(ctx, P(&item)); err != nil {
			return lbResult[T]{}, err
		}
		created := spec.identity(&item)
		if err := lbWait(opts, cmd, a, spec, P(&item), created, false); err != nil {
			return lbResult[T]{}, fmt.Errorf("created %s %s, but could not finish waiting: %w", spec.noun, created, err)
		}
		return lbResult[T]{item: item, state: lbResourceState(P(&item))}, nil
	})
	update := command.Update(opts, spec.noun, detailColumns, func(ctx context.Context, cmd *cobra.Command, input string) (lbResult[T], error) {
		item, err := get(ctx, cmd, input)
		if err != nil {
			return lbResult[T]{}, err
		}
		if err := lbValidateWait(cmd); err != nil {
			return lbResult[T]{}, err
		}
		if err := updatePayload(ctx, cmd, &item); err != nil {
			return lbResult[T]{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return lbResult[T]{}, err
		}
		if _, err := command.PathID(spec.noun, spec.identity(&item).ID); err != nil {
			return lbResult[T]{}, err
		}
		if err := a.Update(ctx, P(&item)); err != nil {
			return lbResult[T]{}, err
		}
		updated := spec.identity(&item)
		if err := lbWait(opts, cmd, a, spec, P(&item), updated, false); err != nil {
			return lbResult[T]{}, fmt.Errorf("updated %s %s, but could not finish waiting: %w", spec.noun, updated, err)
		}
		return lbResult[T]{item: item, state: lbResourceState(P(&item))}, nil
	})
	createPayload, updatePayload = flags(create, true), flags(update, false)
	var deletion command.Identity
	identify := func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		if err := lbValidateWait(cmd); err != nil {
			return command.Identity{}, err
		}
		item, err := get(ctx, cmd, input)
		id := spec.identity(&item)
		if err != nil {
			return id, err
		}
		_, err = command.PathID(spec.noun, id.ID)
		deletion = id
		return id, err
	}
	destroy := func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		var item T
		spec.identify(&item, id)
		if err := a.Destroy(ctx, P(&item)); err != nil {
			return err
		}
		return command.DeletionWaitError(lbWait(opts, cmd, a, spec, P(&item), deletion, true))
	}
	remove := command.Delete(opts, spec.noun, true, identify, destroy)
	listing := command.List(opts, spec.plural, lbIdentityColumns(spec.identity), list)
	reading := command.Get(opts, spec.noun, detailColumns, func(ctx context.Context, cmd *cobra.Command, input string) (lbResult[T], error) {
		item, err := get(ctx, cmd, input)
		return lbResult[T]{item: item, state: lbResourceState(P(&item))}, err
	})
	for _, cmd := range []*cobra.Command{create, update, remove} {
		command.WaitFlags(cmd)
	}
	for _, parent := range []string{spec.parent, spec.otherParent} {
		if parent != "" {
			listing.Flags().String(parent, "", "filter by "+parent+" name or identifier")
			for _, cmd := range []*cobra.Command{reading, update, remove} {
				cmd.Flags().String(parent, "", parent+" name or identifier")
			}
		}
	}
	complete := firstCompletion(command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		return identities(ctx, cmd)
	}))
	for _, cmd := range []*cobra.Command{reading, update, remove} {
		cmd.ValidArgsFunction = complete
	}
	if spec.complete != nil {
		spec.complete(create, get)
		spec.complete(update, get)
	}
	return resource.Noun(spec.noun, spec.plural, "Manage "+strings.ReplaceAll(spec.plural, "-", " "), listing, reading, create, update, remove)
}
