package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type accountUserDetails struct {
	core.UserGetResponse
	APIAccess core.UserCreateAPIAccess `json:"api_access"`
}

func newAccountUserCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[accountUserDetails]{
		{Name: "name", Value: func(u *accountUserDetails) string { return accountUserName(u.FirstName, u.LastName, u.Email) }},
		{Name: "email", Value: func(u *accountUserDetails) string { return u.Email }},
		{Name: "active", Value: func(u *accountUserDetails) string { return strconv.FormatBool(u.Active) }},
		{Name: "identifier", Value: func(u *accountUserDetails) string { return u.Identifier }},
		{Name: "token access", Value: func(u *accountUserDetails) string { return strconv.FormatBool(u.APIAccess.Token) }},
		{Name: "signature access", Value: func(u *accountUserDetails) string { return strconv.FormatBool(u.APIAccess.Signature) }},
	}
	get := command.Get(opts, "user", columns, func(ctx context.Context, cmd *cobra.Command, input string) (accountUserDetails, error) {
		item, err := readAccountUser(ctx, cmd, opts, input)
		access := core.UserCreateAPIAccess{Basic: item.APIAccess.Basic, Token: item.APIAccess.Token != "", Signature: item.APIAccess.Signature != nil && *item.APIAccess.Signature != ""}
		item.APIAccess = core.UserAPIAccess{}
		return accountUserDetails{UserGetResponse: item, APIAccess: access}, err
	})
	remove := command.Delete(opts, "user", false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		item, err := readAccountUser(ctx, cmd, opts, input)
		if err != nil {
			return command.Identity{}, err
		}
		_, err = command.PathID("user", item.Identifier)
		return command.Identity{ID: item.Identifier, Name: accountUserName(item.FirstName, item.LastName, item.Email)}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("user", id)
		if err != nil {
			return err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		return sdk.V1().Core().User().Delete(ctx, path)
	})
	get.ValidArgsFunction = firstCompletion(accountUserCompletion(opts))
	remove.ValidArgsFunction = firstCompletion(accountUserCompletion(opts))
	return resource.Noun("user", "users", "Manage users", newAccountUserList(opts), get, newAccountUserCreate(opts), remove)
}

func accountUserName(first, last, email string) string {
	if name := strings.TrimSpace(first + " " + last); name != "" {
		return name
	}
	return email
}

func newAccountUserList(opts *globalOptions) *cobra.Command {
	var search, organization string
	columns := []resource.Column[core.UserListItem]{
		{Name: "name", Value: func(u *core.UserListItem) string { return accountUserName(u.FirstName, u.LastName, u.Email) }},
		{Name: "email", Value: func(u *core.UserListItem) string { return u.Email }},
		{Name: "active", Value: func(u *core.UserListItem) string { return strconv.FormatBool(u.Active) }},
		{Name: "identifier", Value: func(u *core.UserListItem) string { return u.Identifier }},
	}
	list := command.List(opts, "users", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]core.UserListItem, error) {
		if err := validateTagFlags(cmd, "search", "organization"); err != nil {
			return nil, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		a := sdk.V1().Core().User()
		fetch := a.ListPageFetcher(core.UserListParams{OrganizationIdentifier: organization})
		if search != "" {
			fetch = a.SearchPageFetcher(core.UserSearchParams{Query: search, OrganizationIdentifier: organization})
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(fetch))
	})
	list.Flags().StringVar(&search, "search", "", "search users")
	list.Flags().StringVar(&organization, "organization", "", "filter by organization identifier")
	return list
}

func readAccountUser(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (core.UserGetResponse, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return core.UserGetResponse{}, err
	}
	a := sdk.V1().Core().User()
	id, err := command.Resolve(ctx, "user", input, func(ctx context.Context) ([]command.Identity, error) { return accountUserIdentities(ctx, cmd, a, "") })
	if err != nil {
		return core.UserGetResponse{}, err
	}
	path, err := command.PathID("user", id)
	if err != nil {
		return core.UserGetResponse{}, err
	}
	return a.Get(ctx, path)
}

func newAccountUserCreate(opts *globalOptions) *cobra.Command {
	var groups []string
	var userType string
	var req core.UserCreateRequest
	columns := []resource.Column[core.UserCreateResponse]{{Name: "identifier", Value: func(u *core.UserCreateResponse) string { return u.Identifier }}}
	create := command.Create(opts, "user", columns, func(ctx context.Context, cmd *cobra.Command) (core.UserCreateResponse, error) {
		if err := validateTagFlags(cmd, "email", "last-name", "organization"); err != nil {
			return core.UserCreateResponse{}, err
		}
		payload := req
		switch userType {
		case "user":
			payload.Type = core.UserTypeUser
		case "service-user":
			payload.Type = core.UserTypeServiceUser
		case "hidden-service-user":
			payload.Type = core.UserTypeHiddenServiceUser
		default:
			return core.UserCreateResponse{}, errmap.Usagef("--type must be user, service-user or hidden-service-user")
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return core.UserCreateResponse{}, err
		}
		a := sdk.V1().Core()
		payload.PermissionGroups = make([]string, 0, len(groups))
		for _, group := range groups {
			id, err := resolveAccountGroup(ctx, cmd, a.PermissionGroup(), group)
			if err != nil {
				return core.UserCreateResponse{}, err
			}
			payload.PermissionGroups = append(payload.PermissionGroups, id)
		}
		return a.User().Create(ctx, payload)
	})
	flags := create.Flags()
	flags.StringVar(&req.Email, "email", "", "email address")
	flags.StringVar(&req.FirstName, "first-name", "", "first name")
	flags.StringVar(&req.LastName, "last-name", "", "last name")
	flags.StringVar(&userType, "type", "user", "user, service-user or hidden-service-user")
	flags.BoolVar(&req.Active, "active", true, "create an active user")
	flags.BoolVar(&req.SendPassword, "send-password", false, "ask the API to send a password")
	flags.StringArrayVar(&groups, "permission-group", nil, "permission group name or identifier (repeatable)")
	flags.StringVar(&req.OrganizationIdentifier, "organization", "", "organization identifier")
	flags.StringVar(&req.Language, "language", "", "language")
	flags.StringVar(&req.Address, "address", "", "street address")
	flags.StringVar(&req.City, "city", "", "city")
	flags.StringVar(&req.Country, "country", "", "country")
	flags.StringVar(&req.ZIP, "zip", "", "postal code")
	flags.StringVar(&req.Fax, "fax", "", "fax number")
	flags.StringVar(&req.Phone, "phone", "", "phone number")
	flags.StringVar(&req.MobilePhone, "mobile-phone", "", "mobile phone number")
	flags.StringVar(&req.Position, "position", "", "position")
	flags.BoolVar(&req.APIAccess.Basic, "api-basic", false, "enable basic API access")
	flags.BoolVar(&req.APIAccess.Token, "api-token", false, "enable token API access")
	flags.BoolVar(&req.APIAccess.Signature, "api-signature", false, "enable signature API access")
	command.Required(create, "email", "last-name")
	registerCompletion(create, "permission-group", accountGroupCompletion(opts))
	registerCompletion(create, "type", command.CompleteValues("user", "service-user", "hidden-service-user"))
	create.Example = "  anexia user create --email alex@example.com --first-name Alex --last-name Morgan"
	return create
}

func accountUserIdentities(ctx context.Context, cmd *cobra.Command, a core.UserAPI, input string) ([]command.Identity, error) {
	fetch := a.ListPageFetcher(core.UserListParams{})
	if input != "" {
		fetch = a.SearchPageFetcher(core.UserSearchParams{Query: input})
	}
	users, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(fetch))
	items := make([]command.Identity, 0, len(users))
	for _, u := range users {
		items = append(items, command.Identity{ID: u.Identifier, Name: accountUserName(u.FirstName, u.LastName, u.Email), Code: u.Email})
	}
	return items, err
}

func accountUserCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return accountUserIdentities(ctx, cmd, sdk.V1().Core().User(), prefix)
	})
}
