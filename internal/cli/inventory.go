package cli

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/core/tags"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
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

	return withRequestTimeout(resource.Noun("resource", "resources", "Work with Anexia resources", newInventoryResourceList(opts), get, newInventoryResourceTags(opts)), 2*time.Minute)
}

// The Engine takes about 40s per page regardless of its size.
const resourcePageSize = 1000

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
		if kind != "" && search == "" && tag == "" {
			return nil, errmap.Usagef("--type needs --search or --tag, because the type is read with one request per resource")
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
			return command.WalkPages(ctx, cmd.ErrOrStderr(), limit, resourcePageSize, inventoryResourcePage(a, params))
		}
		return listInventoryResourceType(ctx, cmd, a, params, kind, limit)
	})
	list.Flags().StringVar(&search, "search", "", "search resource names")
	list.Flags().StringVar(&tag, "tag", "", "filter by tag name")
	list.Flags().StringVar(&kind, "type", "", "filter by resource type name or identifier (needs --search or --tag)")
	registerCompletion(list, "tag", inventoryTagNames(opts, "list"))
	return list
}

func inventoryResourcePage(a core.ResourceAPI, params core.ResourceListParams) command.Page[common.Resource] {
	return command.SDKPage(func(ctx context.Context, page paging.Params) (paging.PagedResponse[common.Resource], error) {
		return a.List(ctx, page, params)
	})
}

func listInventoryResourceType(ctx context.Context, cmd *cobra.Command, a core.ResourceAPI, params core.ResourceListParams, kind string, limit int) ([]common.Resource, error) {
	// The SDK exposes resource types only on the detail endpoint.
	matches := []common.Resource{}
	fetch := inventoryResourcePage(a, params)
	_, err := command.WalkPages(ctx, cmd.ErrOrStderr(), 0, resourcePageSize, func(ctx context.Context, page, size int) ([]struct{}, error) {
		items, err := fetch(ctx, page, size)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			path, err := command.PathID("resource", item.Identifier)
			if err != nil {
				return nil, err
			}
			detail, err := a.Get(ctx, path)
			if common.IsNotFoundError(err) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("reading type of resource %q: %w", item.Identifier, err)
			}
			if strings.EqualFold(kind, detail.ResourceType.Name) || strings.EqualFold(kind, detail.ResourceType.Identifier) {
				matches = append(matches, item)
				if limit > 0 && len(matches) == limit {
					return nil, nil
				}
			}
		}
		if len(items) == 0 {
			return nil, nil
		}
		return []struct{}{{}}, nil
	})
	return matches, err
}

func resolveInventoryResource(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (core.ResourceAPI, string, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, "", err
	}
	a := sdk.V1().Core().Resources()
	id, err := command.Resolve(ctx, "resource", input, func(ctx context.Context) ([]command.Identity, error) {
		return inventoryResourceIdentities(ctx, cmd, a, input)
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
		inventoryResourceTagChange(opts, "add", "Add tags, creating missing tags", "tagged"),
		inventoryResourceTagChange(opts, "remove", "Remove tags from a resource", "untagged"))
}

func inventoryResourceTagChange(opts *globalOptions, verb, help, done string) *cobra.Command {
	return &cobra.Command{
		Use:   verb + " <resource> <tag>...",
		Short: help,
		Args:  cobra.MinimumNArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return cobra.NoFileCompletions(cmd, args, prefix)
			}
			return inventoryTagNames(opts, verb)(cmd, args, prefix)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, name := range args[1:] {
				if _, err := command.PathID("tag", name); err != nil {
					return err
				}
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			a, id, err := resolveInventoryResource(ctx, cmd, opts, args[0])
			if err != nil {
				return opts.Fail(fmt.Errorf("resolving resource: %w", err))
			}
			names, paths, err := inventoryRelationTags(ctx, cmd, opts, a, id, verb, args[1:])
			if err != nil {
				return opts.Fail(fmt.Errorf("resolving tags: %w", err))
			}
			var changed []string
			for i, path := range paths {
				applied, err := mutateInventoryTag(ctx, a, verb, id, names[i], path)
				if err != nil {
					if len(changed) > 0 {
						err = fmt.Errorf("already changed %q: %w", changed, err)
					}
					return opts.Fail(fmt.Errorf("%s tag %q on resource %q: %w", verb, names[i], args[0], err))
				}
				if applied {
					changed = append(changed, names[i])
				}
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "%s resource %s\n", done, strings.TrimSpace(args[0]))
			return err
		},
	}
}

func inventoryRelationTags(ctx context.Context, cmd *cobra.Command, opts *globalOptions, a core.ResourceAPI, resourceID, verb string, inputs []string) (names, paths []string, err error) {
	names = make([]string, 0, len(inputs))
	paths = make([]string, 0, len(inputs))
	var assigned []common.Resource
	for _, input := range inputs {
		name := input
		if common.IsEngineIdentifier(input) {
			if verb == "add" {
				c, err := opts.Client(cmd.Flags())
				if err != nil {
					return nil, nil, err
				}
				item, err := readInventoryTag(ctx, cmd, tags.NewAPI(c), input)
				if err != nil {
					return nil, nil, err
				}
				name = item.Name
			} else {
				if assigned == nil {
					var err error
					assigned, err = a.GetTags(ctx, resourceID)
					if err != nil {
						return nil, nil, err
					}
				}
				name = ""
				for _, tag := range assigned {
					if strings.EqualFold(tag.Identifier, input) {
						name = tag.Name
						break
					}
				}
				if name == "" {
					return nil, nil, errmap.Usagef("tag %q is not assigned to the resource", input)
				}
			}
		}
		path, err := command.PathID("tag", name)
		if err != nil {
			return nil, nil, err
		}
		names = append(names, name)
		paths = append(paths, path)
	}
	return names, paths, nil
}

func mutateInventoryTag(ctx context.Context, a core.ResourceAPI, verb, resourceID, name, path string) (bool, error) {
	if verb == "remove" {
		err := a.RemovesTag(ctx, resourceID, path)
		return err == nil, err
	}
	for attempt := 1; ; attempt++ {
		err := a.AssignTag(ctx, resourceID, path)
		if common.IsErrorWithStatusCode(err, http.StatusUnprocessableEntity) {
			assigned, lookupErr := a.GetTags(ctx, resourceID)
			if lookupErr == nil {
				for _, tag := range assigned {
					if tag.Name == name {
						return false, nil
					}
				}
			}
			return false, err
		}
		if attempt == 3 || !common.IsErrorWithStatusCode(err, http.StatusConflict) {
			return err == nil, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func inventoryResourceIdentities(ctx context.Context, cmd *cobra.Command, a core.ResourceAPI, input string) ([]command.Identity, error) {
	items, err := command.WalkPages(ctx, cmd.ErrOrStderr(), 0, resourcePageSize, inventoryResourcePage(a, core.ResourceListParams{Query: &input}))
	matches := make([]command.Identity, 0, len(items))
	for _, item := range items {
		matches = append(matches, command.Identity{ID: item.Identifier, Name: item.Name})
	}
	return matches, err
}

func inventoryTagNames(opts *globalOptions, verb string) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, prefix string) ([]command.Identity, error) {
		var ids []command.Identity
		if verb == "remove" {
			if len(args) == 0 || !common.IsEngineIdentifier(args[0]) {
				return nil, nil
			}
			sdk, err := opts.SDK(cmd.Flags())
			if err != nil {
				return nil, err
			}
			tags, err := sdk.V1().Core().Resources().GetTags(ctx, args[0])
			if err != nil {
				return nil, err
			}
			for _, tag := range tags {
				ids = append(ids, command.Identity{Name: tag.Name})
			}
		} else {
			c, err := opts.Client(cmd.Flags())
			if err != nil {
				return nil, err
			}
			ids, err = tagIdentities(ctx, cmd, tags.NewAPI(c), prefix)
			if err != nil {
				return nil, err
			}
		}
		names := ids[:0]
		for _, item := range ids {
			if verb != "list" {
				if _, err := command.PathID("tag", item.Name); err != nil {
					continue
				}
			}
			names = append(names, command.Identity{Name: item.Name})
		}
		return names, nil
	})
}
