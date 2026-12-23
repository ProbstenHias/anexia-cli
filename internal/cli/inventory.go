package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newInventoryCommands(opts *globalOptions) []*cobra.Command {
	return []*cobra.Command{newInventoryResourceCommand(opts), newInventoryTagCommand(opts), newInventoryServiceCommand(opts)}
}

func newInventoryResourceCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[core.ResourceGetResponse]{
		{Name: "name", Value: func(r *core.ResourceGetResponse) string { return r.Name }},
		{Name: "type", Value: func(r *core.ResourceGetResponse) string { return r.ResourceType.Name }},
		{Name: "service", Value: func(r *core.ResourceGetResponse) string { return r.ServiceName }},
		{Name: "identifier", Value: func(r *core.ResourceGetResponse) string { return r.Identifier }},
	}
	get := command.Get(opts, "resource", columns, func(ctx context.Context, cmd *cobra.Command, input string) (core.ResourceGetResponse, error) {
		a, id, err := resolveInventoryResource(ctx, cmd, opts, input)
		if err != nil {
			return core.ResourceGetResponse{}, err
		}
		return a.Get(ctx, id)
	})
	return resource.Noun("resource", "resources", "Work with Anexia resources", newInventoryResourceList(opts), get, newInventoryResourceTags(opts))
}

func newInventoryResourceList(opts *globalOptions) *cobra.Command {
	var search, tag, kind string
	columns := []resource.Column[common.Resource]{
		{Name: "name", Value: func(r *common.Resource) string { return r.Name }},
		{Name: "identifier", Value: func(r *common.Resource) string { return r.Identifier }},
	}
	list := command.List(opts, "resources", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]common.Resource, error) {
		if err := validateTagFlags(cmd, "search", "tag", "type"); err != nil {
			return nil, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		a := sdk.V1().Core().Resources()
		params := core.ResourceListParams{}
		if search != "" {
			params.Query = &search
		}
		if tag != "" {
			params.TagName = &tag
		}
		if kind == "" {
			return command.Walk(ctx, cmd.ErrOrStderr(), limit, inventoryResourcePage(a, params))
		}
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, inventoryResourcePage(a, params))
		if err != nil {
			return nil, err
		}
		return filterInventoryResourceType(ctx, a, items, kind, limit)
	})
	list.Flags().StringVar(&search, "search", "", "search resource names")
	list.Flags().StringVar(&tag, "tag", "", "filter by tag name")
	list.Flags().StringVar(&kind, "type", "", "filter by resource type name or identifier")
	return list
}

func inventoryResourcePage(a core.ResourceAPI, params core.ResourceListParams) command.Page[common.Resource] {
	return command.SDKPage(func(ctx context.Context, page paging.Params) (paging.PagedResponse[common.Resource], error) {
		return a.List(ctx, page, params)
	})
}

func filterInventoryResourceType(ctx context.Context, a core.ResourceAPI, items []common.Resource, kind string, limit int) ([]common.Resource, error) {
	// The SDK exposes resource types only on the detail endpoint.
	matches := []common.Resource{}
	for _, item := range items {
		path, err := command.PathID("resource", item.Identifier)
		if err != nil {
			return nil, err
		}
		detail, err := a.Get(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("reading type of resource %q: %w", item.Identifier, err)
		}
		if strings.EqualFold(kind, detail.ResourceType.Name) || strings.EqualFold(kind, detail.ResourceType.Identifier) {
			matches = append(matches, item)
			if limit > 0 && len(matches) == limit {
				break
			}
		}
	}
	return matches, nil
}

func resolveInventoryResource(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (core.ResourceAPI, string, error) {
	if _, err := command.PathID("resource", input); err != nil {
		return nil, "", err
	}
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, "", err
	}
	a := sdk.V1().Core().Resources()
	id, err := command.Resolve(ctx, "resource", input, func(ctx context.Context) ([]command.Identity, error) {
		items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, inventoryResourcePage(a, core.ResourceListParams{Query: &input}))
		matches := make([]command.Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, command.Identity{ID: item.Identifier, Name: item.Name})
		}
		return matches, err
	})
	if err != nil {
		return nil, "", err
	}
	path, err := command.PathID("resource", id)
	return a, path, err
}

func newInventoryResourceTags(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[common.Resource]{
		{Name: "name", Value: func(t *common.Resource) string { return t.Name }},
		{Name: "identifier", Value: func(t *common.Resource) string { return t.Identifier }},
	}
	var input string
	list := command.List(opts, "tags", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]common.Resource, error) {
		a, id, err := resolveInventoryResource(ctx, cmd, opts, input)
		if err != nil {
			return nil, err
		}
		items, err := a.GetTags(ctx, id)
		if limit > 0 && len(items) > limit {
			items = items[:limit]
		}
		return items, err
	})
	list.Use = "list <resource>"
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(1)(cmd, args); err != nil {
			return err
		}
		input = args[0]
		return nil
	}
	return resource.Noun("tag", "tags", "Manage a resource's tags", list,
		inventoryResourceTagChange(opts, "add", "Add tags, creating missing tags", "tagged", core.ResourceAPI.AssignTag),
		inventoryResourceTagChange(opts, "remove", "Remove tags from a resource", "untagged", core.ResourceAPI.RemovesTag))
}

func inventoryResourceTagChange(opts *globalOptions, verb, help, done string, change func(core.ResourceAPI, context.Context, string, string) error) *cobra.Command {
	return &cobra.Command{
		Use:               verb + " <resource> <tag>...",
		Short:             help,
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			tags := make([]string, 0, len(args)-1)
			for _, name := range args[1:] {
				path, err := command.PathID("tag", name)
				if err != nil {
					return err
				}
				tags = append(tags, path)
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			a, id, err := resolveInventoryResource(ctx, cmd, opts, args[0])
			if err != nil {
				return opts.Fail(fmt.Errorf("resolving resource: %w", err))
			}
			for i, tag := range tags {
				if err := change(a, ctx, id, tag); err != nil {
					return opts.Fail(fmt.Errorf("%s tag %q on resource %q: %w", verb, args[i+1], args[0], err))
				}
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "%s resource %s\n", done, strings.TrimSpace(args[0]))
			return err
		},
	}
}
