package cli

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newAccountGroupCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[core.PermissionGroup]{
		{Name: "name", Value: func(g *core.PermissionGroup) string { return g.Name }},
		{Name: "comment", Value: func(g *core.PermissionGroup) string { return g.Comment }},
		{Name: "visible", Value: func(g *core.PermissionGroup) string { return strconv.FormatBool(g.Visible) }},
		{Name: "identifier", Value: func(g *core.PermissionGroup) string { return g.Identifier }},
	}
	var organization string
	list := command.List(opts, "permission groups", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]core.PermissionGroup, error) {
		if err := validateTagFlags(cmd, "organization"); err != nil {
			return nil, err
		}
		a, err := accountGroupAPI(opts, cmd)
		if err != nil {
			return nil, err
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(a.ListPageFetcher(core.PermissionGroupListParams{OrganizationIdentifier: organization})))
	})
	list.Flags().StringVar(&organization, "organization", "", "filter by organization identifier")
	get := command.Get(opts, "permission group", columns, func(ctx context.Context, cmd *cobra.Command, input string) (core.PermissionGroup, error) {
		a, path, err := accountGroupPath(ctx, cmd, opts, input)
		if err != nil {
			return core.PermissionGroup{}, err
		}
		return a.Get(ctx, path)
	})
	remove := command.Delete(opts, "permission group", false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		a, path, err := accountGroupPath(ctx, cmd, opts, input)
		if err != nil {
			return command.Identity{}, err
		}
		g, err := a.Get(ctx, path)
		if err != nil {
			return command.Identity{}, err
		}
		_, err = command.PathID("permission group", g.Identifier)
		return command.Identity{ID: g.Identifier, Name: g.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("permission group", id)
		if err != nil {
			return err
		}
		a, err := accountGroupAPI(opts, cmd)
		if err != nil {
			return err
		}
		return a.Delete(ctx, path)
	})
	group := resource.Noun("permission-group", "permission-groups", "Manage permission groups", list, get,
		newAccountGroupCreate(opts), newAccountGroupUpdate(opts, columns), remove, newAccountPermissionCommand(opts))
	completeStorageSelectors(group, accountGroupCompletion(opts))
	return group
}

func accountGroupAPI(opts *globalOptions, cmd *cobra.Command) (core.PermissionGroupAPI, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, err
	}
	return sdk.V1().Core().PermissionGroup(), nil
}

func accountGroupPath(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (core.PermissionGroupAPI, string, error) {
	a, err := accountGroupAPI(opts, cmd)
	if err != nil {
		return nil, "", err
	}
	id, err := resolveAccountGroup(ctx, cmd, a, input)
	if err != nil {
		return nil, "", err
	}
	path, err := command.PathID("permission group", id)
	return a, path, err
}

func newAccountGroupCreate(opts *globalOptions) *cobra.Command {
	var req core.PermissionGroupCreateRequest
	var permissions []string
	columns := []resource.Column[core.PermissionGroupCreateResponse]{{Name: "identifier", Value: func(g *core.PermissionGroupCreateResponse) string { return g.Identifier }}}
	create := command.Create(opts, "permission group", columns, func(ctx context.Context, cmd *cobra.Command) (core.PermissionGroupCreateResponse, error) {
		if err := validateTagFlags(cmd, "name", "organization"); err != nil {
			return core.PermissionGroupCreateResponse{}, err
		}
		a, err := accountGroupAPI(opts, cmd)
		if err != nil {
			return core.PermissionGroupCreateResponse{}, err
		}
		resolve := accountPermissionResolver(ctx, a, req.OrganizationIdentifier)
		payload := req
		payload.Permissions = make([]common.Resource, 0, len(permissions))
		for _, input := range permissions {
			permission, err := resolve(input)
			if err != nil {
				return core.PermissionGroupCreateResponse{}, err
			}
			payload.Permissions = append(payload.Permissions, permission)
		}
		return a.Create(ctx, payload)
	})
	flags := create.Flags()
	flags.StringVar(&req.Name, "name", "", "permission group name")
	flags.StringVar(&req.Comment, "comment", "", "comment")
	flags.BoolVar(&req.Visible, "visible", true, "make the group visible")
	flags.StringVar(&req.OrganizationIdentifier, "organization", "", "organization identifier")
	flags.StringArrayVar(&permissions, "permission", nil, "permission name or identifier (repeatable)")
	command.Required(create, "name")
	registerCompletion(create, "permission", permissionCompletion(opts, false))
	create.Example = "  anexia permission-group create --name operators --comment 'Storefront operators'"
	return create
}

func newAccountGroupUpdate(opts *globalOptions, columns []resource.Column[core.PermissionGroup]) *cobra.Command {
	var name, comment string
	var visible bool
	var add, remove []string
	update := command.Update(opts, "permission group", columns, func(ctx context.Context, cmd *cobra.Command, input string) (core.PermissionGroup, error) {
		if err := command.RequireChanges(cmd, "name", "comment", "visible", "add-permission", "remove-permission"); err != nil {
			return core.PermissionGroup{}, err
		}
		if err := validateTagFlags(cmd, "name", "comment"); err != nil {
			return core.PermissionGroup{}, err
		}
		a, path, err := accountGroupPath(ctx, cmd, opts, input)
		if err != nil {
			return core.PermissionGroup{}, err
		}
		var req core.PermissionGroupUpdateRequest
		if cmd.Flags().Changed("name") {
			req.Name = &name
		}
		if cmd.Flags().Changed("comment") {
			req.Comment = &comment
		}
		if cmd.Flags().Changed("visible") {
			req.Visible = &visible
		}
		if len(add)+len(remove) > 0 {
			group, err := a.Get(ctx, path)
			if err != nil {
				return core.PermissionGroup{}, err
			}
			ids, err := editAccountPermissions(ctx, group.Permissions, accountPermissionResolver(ctx, a, group.OrganizationIdentifier), add, remove)
			if err != nil {
				return core.PermissionGroup{}, err
			}
			if len(ids) == 0 {
				return core.PermissionGroup{}, errmap.Usagef("cannot remove the last permission: the SDK omits an empty permissions list")
			}
			req.Permissions = &ids
		}
		if _, err := a.Update(ctx, path, req); err != nil {
			return core.PermissionGroup{}, err
		}
		group, err := a.Get(ctx, path)
		if err != nil {
			return core.PermissionGroup{}, fmt.Errorf("update succeeded but reading back the permission group failed: %w", err)
		}
		return group, nil
	})
	flags := update.Flags()
	flags.StringVar(&name, "name", "", "new permission group name")
	flags.StringVar(&comment, "comment", "", "new non-empty comment")
	flags.BoolVar(&visible, "visible", false, "set group visibility")
	flags.StringArrayVar(&add, "add-permission", nil, "permission name or identifier to add (repeatable)")
	flags.StringArrayVar(&remove, "remove-permission", nil, "permission name or identifier to remove (repeatable)")
	registerCompletion(update, "add-permission", permissionCompletion(opts, false))
	registerCompletion(update, "remove-permission", permissionCompletion(opts, true))
	update.Example = "  anexia permission-group update operators --comment 'Production operators'"
	return update
}

func editAccountPermissions(ctx context.Context, existing []common.Resource, resolve func(string) (common.Resource, error), add, remove []string) ([]string, error) {
	ids := make([]string, 0, len(existing)+len(add))
	for _, p := range existing {
		ids = append(ids, p.Identifier)
	}
	for _, input := range add {
		p, err := resolve(input)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(ids, func(id string) bool { return strings.EqualFold(id, p.Identifier) }) {
			ids = append(ids, p.Identifier)
		}
	}
	for _, input := range remove {
		id, err := command.Resolve(ctx, "assigned permission", input, func(context.Context) ([]command.Identity, error) {
			items := make([]command.Identity, 0, len(existing))
			for _, p := range existing {
				items = append(items, command.Identity{ID: p.Identifier, Name: p.Name})
			}
			return items, nil
		})
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(existing, func(p common.Resource) bool { return strings.EqualFold(p.Identifier, id) }) {
			return nil, errmap.Usagef("permission %q is not assigned to the group", input)
		}
		ids = slices.DeleteFunc(ids, func(current string) bool { return strings.EqualFold(current, id) })
	}
	return ids, nil
}

func accountPermissionResolver(ctx context.Context, a core.PermissionGroupAPI, organization string) func(string) (common.Resource, error) {
	var identities []command.Identity
	return func(input string) (common.Resource, error) {
		id, err := command.Resolve(ctx, "permission", input, func(ctx context.Context) ([]command.Identity, error) {
			if identities != nil {
				return identities, nil
			}
			var err error
			identities, err = permissionIdentities(ctx, a, organization)
			return identities, err
		})
		if err != nil {
			return common.Resource{}, err
		}
		for _, p := range identities {
			if strings.EqualFold(p.ID, id) {
				return common.Resource{Identifier: id, Name: p.Name}, nil
			}
		}
		return common.Resource{Identifier: id}, nil
	}
}

func newAccountPermissionCommand(opts *globalOptions) *cobra.Command {
	var organization, service string
	columns := []resource.Column[common.Resource]{
		{Name: "name", Value: func(p *common.Resource) string { return p.Name }},
		{Name: "identifier", Value: func(p *common.Resource) string { return p.Identifier }},
	}
	list := command.List(opts, "permissions", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]common.Resource, error) {
		if err := validateTagFlags(cmd, "organization", "service"); err != nil {
			return nil, err
		}
		a, err := accountGroupAPI(opts, cmd)
		if err != nil {
			return nil, err
		}
		id, err := resolveTagService(ctx, cmd, opts, service)
		if err != nil {
			return nil, err
		}
		items, err := a.ListPermissions(ctx, core.PermissionListParams{OrganizationIdentifier: organization, ServiceIdentifier: id})
		if limit > 0 && len(items) > limit {
			items = items[:limit]
		}
		return items, err
	})
	list.Flags().StringVar(&organization, "organization", "", "filter by organization identifier")
	list.Flags().StringVar(&service, "service", "", "filter by service name or identifier")
	registerCompletion(list, "service", serviceCompletion(opts))
	return resource.Noun("permission", "permissions", "Browse available permissions", list)
}

func permissionIdentities(ctx context.Context, a core.PermissionGroupAPI, organization string) ([]command.Identity, error) {
	permissions, err := a.ListPermissions(ctx, core.PermissionListParams{OrganizationIdentifier: organization})
	if err != nil {
		return nil, err
	}
	identities := make([]command.Identity, 0, len(permissions))
	for _, p := range permissions {
		identities = append(identities, command.Identity{ID: p.Identifier, Name: p.Name})
	}
	return identities, nil
}

func permissionCompletion(opts *globalOptions, assigned bool) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, _ string) ([]command.Identity, error) {
		a, err := accountGroupAPI(opts, cmd)
		if err != nil {
			return nil, err
		}
		if cmd.Flags().Lookup("organization") != nil {
			org, err := cmd.Flags().GetString("organization")
			if err != nil {
				return nil, err
			}
			return permissionIdentities(ctx, a, org)
		}
		if len(args) == 0 {
			return nil, nil
		}
		_, path, err := accountGroupPath(ctx, cmd, opts, args[0])
		if err != nil {
			return nil, err
		}
		group, err := a.Get(ctx, path)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return permissionIdentities(ctx, a, group.OrganizationIdentifier)
		}
		ids := make([]command.Identity, 0, len(group.Permissions))
		for _, p := range group.Permissions {
			ids = append(ids, command.Identity{ID: p.Identifier, Name: p.Name})
		}
		return ids, nil
	})
}
