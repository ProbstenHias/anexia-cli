package cli

import (
	"context"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api/types"
	e5e "go.anx.io/go-anxcloud/pkg/apis/e5e/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newFunctionCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Noun("function", "functions", "Manage e5e functions and applications", newFunctionAppCommand(opts))
	cmd.Aliases = append(cmd.Aliases, "e5e")
	cmd.AddCommand(functionResource(opts).reads()...)
	cmd.AddCommand(newFunctionWriteCommand(opts, true), newFunctionWriteCommand(opts, false))

	return cmd
}

type e5eResource[T any, P interface {
	*T
	types.Object
}] struct {
	opts         *globalOptions
	noun, plural string
	identity     func(*T) command.Identity
	object       func(string) P
	columns      []resource.Column[T]
	redact       func(*T)
}

func (r e5eResource[T, P]) list(ctx context.Context, cmd *cobra.Command, limit int) ([]T, error) {
	a, err := r.opts.API(cmd.Flags())
	if err != nil {
		return nil, err
	}
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[T](a, r.object("")))
	if r.redact != nil {
		err = safeFunctionError(err)
	}
	return items, err
}

func (r e5eResource[T, P]) resolve(ctx context.Context, cmd *cobra.Command, input string) (string, error) {
	id, err := command.Resolve(ctx, r.noun, input, func(ctx context.Context) ([]command.Identity, error) { return r.identities(ctx, cmd) })
	if err != nil {
		return "", err
	}
	_, err = command.PathID(r.noun, id)
	return id, err
}

func (r e5eResource[T, P]) get(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
	var zero T
	id, err := r.resolve(ctx, cmd, input)
	if err != nil {
		return zero, err
	}
	a, err := r.opts.API(cmd.Flags())
	if err != nil {
		return zero, err
	}
	item := r.object(id)
	err = a.Get(ctx, item)
	if r.redact != nil {
		err = safeFunctionError(err)
	}
	return *item, err
}

func (r e5eResource[T, P]) reads() []*cobra.Command {
	children := []*cobra.Command{
		command.List(r.opts, r.plural, r.columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]T, error) {
			items, err := r.list(ctx, cmd, limit)
			if r.redact != nil {
				for i := range items {
					r.redact(&items[i])
				}
			}
			return items, err
		}),
		command.Get(r.opts, r.noun, r.columns, func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
			item, err := r.get(ctx, cmd, input)
			if r.redact != nil {
				r.redact(&item)
			}
			return item, err
		}),
		command.Delete(r.opts, r.noun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
			item, err := r.get(ctx, cmd, input)
			if err != nil {
				return command.Identity{}, err
			}
			identity := r.identity(&item)
			_, err = command.PathID(r.noun, identity.ID)
			return identity, err
		}, func(ctx context.Context, cmd *cobra.Command, id string) error {
			a, err := r.opts.API(cmd.Flags())
			if err != nil {
				return err
			}
			err = a.Destroy(ctx, r.object(id))
			if r.redact != nil {
				err = safeFunctionError(err)
			}
			return err
		}),
	}
	for _, child := range children[1:] {
		child.ValidArgsFunction = firstCompletion(r.completion())
	}
	return children
}

func appResource(opts *globalOptions) e5eResource[e5e.Application, *e5e.Application] {
	return e5eResource[e5e.Application, *e5e.Application]{
		opts: opts, noun: "application", plural: "applications",
		object:   func(id string) *e5e.Application { return &e5e.Application{Identifier: id} },
		identity: func(a *e5e.Application) command.Identity { return command.Identity{ID: a.Identifier, Name: a.Name} },
		columns: []resource.Column[e5e.Application]{
			{Name: "name", Value: func(a *e5e.Application) string { return a.Name }},
			{Name: "identifier", Value: func(a *e5e.Application) string { return a.Identifier }},
		},
	}
}

func newFunctionAppCommand(opts *globalOptions) *cobra.Command {
	r := appResource(opts)
	save := func(ctx context.Context, cmd *cobra.Command, input string) (e5e.Application, error) {
		var item e5e.Application
		name, err := cmd.Flags().GetString("name")
		if err != nil {
			return item, err
		}
		if name == "" {
			return item, errmap.Usagef("--name must not be empty")
		}
		item.Name = name
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		if input == "" && cmd.Name() == "create" {
			err = a.Create(ctx, &item)
			return item, err
		}
		item.Identifier, err = r.resolve(ctx, cmd, input)
		if err != nil {
			return item, err
		}
		err = a.Update(ctx, &item)
		return item, err
	}
	create := command.Create(opts, r.noun, r.columns, func(ctx context.Context, cmd *cobra.Command) (e5e.Application, error) { return save(ctx, cmd, "") })
	update := command.Update(opts, r.noun, r.columns, save)
	update.ValidArgsFunction = firstCompletion(r.completion())
	for _, cmd := range []*cobra.Command{create, update} {
		cmd.Flags().String("name", "", "application name")
		command.Required(cmd, "name")
	}
	create.Example = "  anexia function app create --name storefront"
	update.Example = "  anexia function app update storefront --name storefront-prod"
	return resource.Noun("app", "apps", "Manage e5e applications", append(r.reads(), create, update)...)
}

func functionResource(opts *globalOptions) e5eResource[e5e.Function, *e5e.Function] {
	return e5eResource[e5e.Function, *e5e.Function]{
		opts: opts, noun: "function", plural: "functions",
		object:   func(id string) *e5e.Function { return &e5e.Function{Identifier: id} },
		identity: func(f *e5e.Function) command.Identity { return command.Identity{ID: f.Identifier, Name: f.Name} },
		redact:   redactFunction,
		columns: []resource.Column[e5e.Function]{
			{Name: "name", Value: func(f *e5e.Function) string { return f.Name }},
			{Name: "runtime", Value: func(f *e5e.Function) string { return f.Runtime }},
			{Name: "state", Value: func(f *e5e.Function) string { return f.State }},
			{Name: "identifier", Value: func(f *e5e.Function) string { return f.Identifier }},
		},
	}
}

func redactFunction(f *e5e.Function) {
	f.StorageBackendMeta = nil
	if f.EnvironmentVariables == nil {
		return
	}
	for i := range *f.EnvironmentVariables {
		variable := &(*f.EnvironmentVariables)[i]
		if variable.Secret {
			variable.Value = ""
		}
	}
}

func (r e5eResource[T, P]) identities(ctx context.Context, cmd *cobra.Command) ([]command.Identity, error) {
	items, err := r.list(ctx, cmd, 0)
	identities := make([]command.Identity, 0, len(items))
	for i := range items {
		identities = append(identities, r.identity(&items[i]))
	}
	return identities, err
}

func (r e5eResource[T, P]) completion() cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		return r.identities(ctx, cmd)
	})
}
