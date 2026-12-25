package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api/types"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLBCommand(opts *globalOptions) *cobra.Command {
	return resource.Group("lb", "Load balancing",
		newLBLoadBalancerCommand(opts), newLBBackendCommand(opts), newLBServerCommand(opts), newLBFrontendCommand(opts), newLBBindCommand(opts),
		newLBACLCommand(opts), newLBRuleCommand(opts), newLBMapCommand(opts), newLBCertificateCommand(opts), newLBSwitchingRuleCommand(opts),
		newLBClusterCommand(opts), newLBNodeCommand(opts), newLBClusterBalancerCommand(opts))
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
	get := func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		var item T
		for _, parent := range []string{spec.parent, spec.otherParent} {
			if cmd.Flags().Changed(parent) {
				if common.IsEngineIdentifier(input) {
					return item, errmap.Usagef("--%s only narrows name lookup; omit it when using an identifier", parent)
				}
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
			items, err := list(ctx, cmd, 0)
			identities := make([]command.Identity, 0, len(items))
			for i := range items {
				identities = append(identities, spec.identity(&items[i]))
			}
			return identities, err
		})
		if err != nil {
			return item, err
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
	var createPayload, updatePayload lbPayload[T]
	create := command.Create(opts, spec.noun, spec.columns, func(ctx context.Context, cmd *cobra.Command) (T, error) {
		var item T
		if err := lbValidateWait(cmd); err != nil {
			return item, err
		}
		if err := createPayload(ctx, cmd, &item); err != nil {
			return item, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		if err := a.Create(ctx, P(&item)); err != nil {
			return item, err
		}
		created := spec.identity(&item)
		if err := lbWait(opts, cmd, a, spec, P(&item), false); err != nil {
			return item, fmt.Errorf("created %s %s, but could not finish waiting: %w", spec.noun, created, err)
		}
		return item, nil
	})
	update := command.Update(opts, spec.noun, spec.columns, func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		item, err := get(ctx, cmd, input)
		if err != nil {
			return item, err
		}
		if err := lbValidateWait(cmd); err != nil {
			return item, err
		}
		if err := updatePayload(ctx, cmd, &item); err != nil {
			return item, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		if _, err := command.PathID(spec.noun, spec.identity(&item).ID); err != nil {
			return item, err
		}
		if err := a.Update(ctx, P(&item)); err != nil {
			return item, err
		}
		updated := spec.identity(&item)
		if err := lbWait(opts, cmd, a, spec, P(&item), false); err != nil {
			return item, fmt.Errorf("updated %s %s, but could not finish waiting: %w", spec.noun, updated, err)
		}
		return item, nil
	})
	createPayload, updatePayload = flags(create, true), flags(update, false)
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
		return command.DeletionWaitError(lbWait(opts, cmd, a, spec, P(&item), true))
	}
	remove := command.Delete(opts, spec.noun, true, identify, destroy)
	listing := command.List(opts, spec.plural, spec.columns, list)
	reading := command.Get(opts, spec.noun, spec.columns, get)
	for _, cmd := range []*cobra.Command{create, update, remove} {
		command.WaitFlags(cmd)
	}
	for _, parent := range []string{spec.parent, spec.otherParent} {
		if parent != "" {
			listing.Flags().String(parent, "", "filter by "+parent+" name or identifier")
			for _, cmd := range []*cobra.Command{reading, update, remove} {
				cmd.Flags().String(parent, "", parent+" name or identifier (only narrows name lookup)")
			}
		}
	}
	return resource.Noun(spec.noun, spec.plural, "Manage "+strings.ReplaceAll(spec.plural, "-", " "), listing, reading, create, update, remove)
}
