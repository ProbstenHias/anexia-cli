package cli

import (
	"context"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newStorageCommand(opts *globalOptions) *cobra.Command {
	group := resource.Group("storage", "Object storage (beta)")
	group.AddCommand(
		newStorageBucket(opts),
		newStorageTenant(opts),
		newStorageUser(opts),
		newStorageKey(opts),
		newStorageInterface(opts),
		storageRead(opts, "endpoint", "endpoints", func(id string) *storage.Endpoint { return &storage.Endpoint{Identifier: id} },
			func(e *storage.Endpoint) command.Identity {
				e.EndpointPassword = ""
				name := e.Name
				if name == "" {
					name = e.URL
				}
				return command.Identity{ID: e.Identifier, Name: name, Code: e.URL}
			}),

		storageRead(opts, "region", "regions", func(id string) *storage.Region { return &storage.Region{Identifier: id} },
			storageRegionIdentity),
		storageRead(opts, "backend", "backends", func(id string) *storage.S3Backend { return &storage.S3Backend{Identifier: id} },
			func(b *storage.S3Backend) command.Identity {
				b.BackendPassword = ""
				return command.Identity{ID: b.Identifier, Name: b.Name}
			}),
	)
	return group
}

type storageObject[T any] interface {
	*T
	types.IdentifiedObject
}

func storageResolve[T any](ctx context.Context, cmd *cobra.Command, a api.API, noun, input string, filter types.FilterObject, identity func(*T) command.Identity) (string, error) {
	return command.Resolve(ctx, noun, input, func(ctx context.Context) ([]command.Identity, error) {
		return storageIdentities(ctx, cmd, a, filter, identity)
	})
}

func storageRead[T any, P storageObject[T]](opts *globalOptions, noun, plural string, object func(string) P, identity func(*T) command.Identity, columns ...resource.Column[T]) *cobra.Command {
	if len(columns) == 0 {
		columns = []resource.Column[T]{
			{Name: "name", Value: func(item *T) string { return identity(item).Name }},
			{Name: "identifier", Value: func(item *T) string { return identity(item).ID }},
		}
	}
	list := command.List(opts, plural, columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]T, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[T](a, object("")))
		for i := range items {
			identity(&items[i])
		}
		return items, err
	})
	get := command.Get(opts, noun, columns, func(ctx context.Context, cmd *cobra.Command, input string) (T, error) {
		var zero T
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return zero, err
		}
		id, err := storageID(ctx, cmd, a, noun, input, object(""), identity)
		if err != nil {
			return zero, err
		}
		item := object(id)
		if err := a.Get(ctx, item); err != nil {
			return zero, err
		}
		identity(item)
		return *item, nil
	})
	get.ValidArgsFunction = firstCompletion(storageCompletion(opts, object(""), identity))
	return resource.Noun(noun, plural, "Work with storage "+plural, list, get)
}

func storageIdentities[T any](ctx context.Context, cmd *cobra.Command, a api.API, filter types.FilterObject, identity func(*T) command.Identity) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.LegacyPage[T](a, filter))
	ids := make([]command.Identity, 0, len(items))
	for i := range items {
		ids = append(ids, identity(&items[i]))
	}
	return ids, err
}

func storageCompletion[T any](opts *globalOptions, filter types.FilterObject, identity func(*T) command.Identity) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return storageIdentities(ctx, cmd, a, filter, identity)
	})
}

func storageRegionIdentity(r *storage.Region) command.Identity {
	return command.Identity{ID: r.Identifier, Name: r.Name}
}

func storageBackendIdentity(b *storage.S3Backend) command.Identity {
	return command.Identity{ID: b.Identifier, Name: b.Name}
}

func completeStorageSelectors(group *cobra.Command, complete cobra.CompletionFunc) {
	for _, cmd := range group.Commands() {
		switch cmd.Name() {
		case "get", "update", "delete":
			cmd.ValidArgsFunction = firstCompletion(complete)
		}
	}
}
