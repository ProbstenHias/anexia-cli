package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api/types"
	frontier "go.anx.io/go-anxcloud/pkg/apis/frontier/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newAPIGatewayCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Group("api-gateway", "Manage Frontier APIs", newFrontierAPI(opts), newFrontierEndpoint(opts), newFrontierAction(opts), newFrontierDeployment(opts))
	cmd.Aliases = []string{"frontier", "api-gateways"}
	return cmd
}

type frontierResource[T any, P interface {
	*T
	types.Object
}] struct {
	opts         *globalOptions
	noun, plural string
	object       func(string) P
	identity     func(*T) command.Identity
	scopeFlag    string
	scopeID      func(*T) string
	scopeResolve func(context.Context, *cobra.Command, string) (string, error)
	detail       []resource.Column[T]
}

func (r frontierResource[T, P]) columns() []resource.Column[T] {
	return append([]resource.Column[T]{
		{Name: "name", Value: func(t *T) string { return r.identity(t).Name }},
		{Name: "identifier", Value: func(t *T) string { return r.identity(t).ID }},
	}, r.detail...)
}

func (r frontierResource[T, P]) scope(ctx context.Context, cmd *cobra.Command) (string, error) {
	if r.scopeFlag == "" {
		return "", nil
	}
	value, err := cmd.Flags().GetString(r.scopeFlag)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", errmap.Usagef("--%s must not be empty", r.scopeFlag)
	}
	return r.scopeResolve(ctx, cmd, value)
}

func (r frontierResource[T, P]) list(ctx context.Context, cmd *cobra.Command, scope string, limit int) ([]T, error) {
	a, err := r.opts.API(cmd.Flags())
	if err != nil {
		return nil, err
	}
	fetch := command.LegacyPage[T](a, r.object(""))
	if scope == "" {
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, fetch)
	}
	matched := []T{}
	done := errors.New("scope limit reached")
	_, err = command.Walk(ctx, cmd.ErrOrStderr(), 0, func(ctx context.Context, page, size int) ([]T, error) {
		batch, err := fetch(ctx, page, size)
		if err != nil {
			return nil, err
		}
		for i := range batch {
			if strings.EqualFold(r.scopeID(&batch[i]), scope) {
				matched = append(matched, batch[i])
			}
		}
		if limit > 0 && len(matched) >= limit {
			return nil, done
		}
		if len(batch) == 0 {
			return nil, nil
		}
		return batch, nil
	})
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	if errors.Is(err, done) {
		err = nil
	}
	return matched, err
}

func (r frontierResource[T, P]) resolve(ctx context.Context, cmd *cobra.Command, input, scope string) (string, error) {
	id, err := command.Resolve(ctx, r.noun, input, func(ctx context.Context) ([]command.Identity, error) { return r.identities(ctx, cmd, scope) })
	if err != nil {
		return "", err
	}
	_, err = command.PathID(r.noun, id)
	return id, err
}

func (r frontierResource[T, P]) get(ctx context.Context, cmd *cobra.Command, input, scope string) (T, error) {
	var empty T
	id, err := r.resolve(ctx, cmd, input, scope)
	if err != nil {
		return empty, err
	}
	a, err := r.opts.API(cmd.Flags())
	if err != nil {
		return empty, err
	}
	item := r.object(id)
	if err := a.Get(ctx, item); err != nil {
		return empty, err
	}
	actualID, err := item.GetIdentifier(ctx)
	if err != nil {
		return empty, err
	}
	if !strings.EqualFold(id, actualID) {
		return empty, errors.New("response contained a different identifier than requested")
	}
	if scope != "" && !strings.EqualFold(r.scopeID(item), scope) {
		return empty, errmap.Usagef("%s does not belong to the specified --%s", r.noun, r.scopeFlag)
	}
	return *item, nil
}

func (r frontierResource[T, P]) reads() []*cobra.Command {
	get := func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		scope, err := r.scope(ctx, cmd)
		if err != nil {
			var empty T
			return empty, err
		}
		return r.get(ctx, cmd, input, scope)
	}
	return []*cobra.Command{
		command.List(r.opts, r.plural, r.columns(), func(ctx context.Context, cmd *cobra.Command, limit int) ([]T, error) {
			scope, err := r.scope(ctx, cmd)
			if err != nil {
				return nil, err
			}
			return r.list(ctx, cmd, scope, limit)
		}),
		command.Get(r.opts, r.noun, r.columns(), get),
		command.Delete(r.opts, r.noun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
			item, err := get(ctx, cmd, input)
			id := r.identity(&item)
			if err != nil {
				return id, err
			}
			_, err = command.PathID(r.noun, id.ID)
			return id, err
		}, func(ctx context.Context, cmd *cobra.Command, id string) error {
			a, err := r.opts.API(cmd.Flags())
			if err != nil {
				return err
			}
			return a.Destroy(ctx, r.object(id))
		}),
	}
}

func (r frontierResource[T, P]) writes(apply func(context.Context, *cobra.Command, *T, string) error) (create, update *cobra.Command) {
	save := func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		var item T
		scope, err := r.scope(ctx, cmd)
		if err != nil {
			return item, err
		}
		if cmd.Name() == "update" {
			item, err = r.get(ctx, cmd, input, scope)
			if err != nil {
				return item, err
			}
		}
		if err := apply(ctx, cmd, &item, scope); err != nil {
			return item, err
		}
		a, err := r.opts.API(cmd.Flags())
		if err != nil {
			return item, err
		}
		if cmd.Name() == "create" {
			err = a.Create(ctx, P(&item))
		} else {
			err = a.Update(ctx, P(&item))
		}
		return item, err
	}
	return command.Create(r.opts, r.noun, r.columns(), func(ctx context.Context, cmd *cobra.Command) (T, error) { return save(ctx, cmd, "") }), command.Update(r.opts, r.noun, r.columns(), save)
}

func (r frontierResource[T, P]) group(help string, verbs ...*cobra.Command) *cobra.Command {
	children := append(r.reads(), verbs...)
	if r.scopeFlag != "" {
		for _, cmd := range children {
			cmd.Flags().String(r.scopeFlag, "", r.scopeFlag+" name or identifier")
			command.Required(cmd, r.scopeFlag)
			if r.scopeFlag == "api" {
				registerCompletion(cmd, r.scopeFlag, frontierAPIs(r.opts).completion(false))
			} else {
				registerCompletion(cmd, r.scopeFlag, frontierEndpoints(r.opts).completion(false))
			}
		}
	}
	for _, cmd := range children {
		if cmd.Name() != "list" && cmd.Name() != "create" {
			cmd.ValidArgsFunction = firstCompletion(r.completion(true))
		}
	}
	return resource.Noun(r.noun, r.plural, help, children...)
}

func frontierString(cmd *cobra.Command, flag string, dest *string) error {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	value, err := cmd.Flags().GetString(flag)
	if err != nil {
		return err
	}
	if strings.TrimSpace(value) == "" {
		return errmap.Usagef("--%s must not be empty", flag)
	}
	*dest = value
	return nil
}

func frontierAPIs(opts *globalOptions) frontierResource[frontier.API, *frontier.API] {
	return frontierResource[frontier.API, *frontier.API]{opts: opts, noun: "api", plural: "apis", object: func(id string) *frontier.API { return &frontier.API{Identifier: id} }, identity: func(a *frontier.API) command.Identity { return command.Identity{ID: a.Identifier, Name: a.Name} }}
}

func newFrontierAPI(opts *globalOptions) *cobra.Command {
	r := frontierAPIs(opts)
	create, update := r.writes(func(_ context.Context, cmd *cobra.Command, a *frontier.API, _ string) error {
		if cmd.Name() == "update" {
			if err := command.RequireChanges(cmd, "name", "description"); err != nil {
				return err
			}
		} else {
			a.TransferProtocol = string(frontier.TransferProtocolHTTP)
		}
		if err := frontierString(cmd, "name", &a.Name); err != nil {
			return err
		}
		if cmd.Flags().Changed("description") {
			text, err := cmd.Flags().GetString("description")
			if err != nil {
				return err
			}
			a.Description = &text
		}
		a.DeploymentIdentifier = ""
		return nil
	})
	for _, cmd := range []*cobra.Command{create, update} {
		cmd.Flags().String("name", "", "API name")
		cmd.Flags().String("description", "", "API description")
	}
	command.Required(create, "name")
	create.Example = "  anexia api-gateway api create --name storefront"
	update.Example = "  anexia api-gateway api update storefront --description 'Public storefront API'"
	return r.group("Manage Frontier APIs", create, update)
}

func (r frontierResource[T, P]) identities(ctx context.Context, cmd *cobra.Command, scope string) ([]command.Identity, error) {
	items, err := r.list(ctx, cmd, scope, 0)
	ids := make([]command.Identity, 0, len(items))
	for i := range items {
		ids = append(ids, r.identity(&items[i]))
	}
	return ids, err
}

func (r frontierResource[T, P]) completion(scoped bool) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		scope := ""
		if scoped {
			var err error
			scope, err = r.scope(ctx, cmd)
			if err != nil {
				return nil, err
			}
		}
		return r.identities(ctx, cmd, scope)
	})
}
