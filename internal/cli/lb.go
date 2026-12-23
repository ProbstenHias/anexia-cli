package cli

import (
	"context"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api/types"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLBCommand(opts *globalOptions) *cobra.Command {
	return resource.Group("lb", "Load balancing", newLBLoadBalancerCommand(opts))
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
		if err := createPayload(ctx, cmd, &item); err != nil {
			return item, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		err = a.Create(ctx, P(&item))
		return item, err
	})
	update := command.Update(opts, spec.noun, spec.columns, func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		item, err := get(ctx, cmd, input)
		if err != nil {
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
		err = a.Update(ctx, P(&item))
		return item, err
	})
	createPayload, updatePayload = flags(create, true), flags(update, false)
	remove := command.Delete(opts, spec.noun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		item, err := get(ctx, cmd, input)
		id := spec.identity(&item)
		if err != nil {
			return id, err
		}
		_, err = command.PathID(spec.noun, id.ID)
		return id, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		var item T
		spec.identify(&item, id)
		return a.Destroy(ctx, P(&item))
	})
	return resource.Noun(spec.noun, spec.plural, "Manage "+spec.plural,
		command.List(opts, spec.plural, spec.columns, list), command.Get(opts, spec.noun, spec.columns, get), create, update, remove)
}
