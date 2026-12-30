package cli

import (
	"context"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	legacyservice "go.anx.io/go-anxcloud/pkg/core/service"
	"go.anx.io/go-anxcloud/pkg/core/tags"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

// queryValue escapes a value destined for a legacy client's query string.
//
// The core/tags client builds its URLs with fmt.Sprintf and no escaping, so a
// filter containing a space fails the request and one containing an ampersand
// injects further parameters. Not every legacy client needs this: the ipam ones
// behind the network commands escape their own filters, and escaping those here
// too would double it. The generic client escapes for itself throughout.
func queryValue(v string) string {
	return url.QueryEscape(v)
}

// pathValue escapes an identifier destined for a legacy client's URL path.
//
// Unescaped, a question mark in an identifier ends the path and the rest
// becomes query parameters, so the request addresses a different object than
// the user named and can override the flags they passed. On a delete that
// means removing the wrong tag and reporting success. Query escaping is not
// interchangeable here: it encodes a space as a plus, which a path reader takes
// literally.
func pathValue(v string) string {
	return url.PathEscape(v)
}

// The new SDK drops service_identifier from tag deletion requests.
func newInventoryTagCommand(opts *globalOptions) *cobra.Command {
	group := resource.Noun("tag", "tags", "Work with Anexia tags",
		newCoreTagListCommand(opts),
		newCoreTagGetCommand(opts),
		newCoreTagCreateCommand(opts),
		newCoreTagDeleteCommand(opts),
	)
	completeStorageSelectors(group, tagCompletion(opts))
	return group
}

func newCoreTagListCommand(opts *globalOptions) *cobra.Command {
	var (
		name         string
		service      string
		organization string
		order        string
		descending   bool
	)

	cmd := command.List(opts, "tags", tagSummaryColumns(), func(ctx context.Context, cmd *cobra.Command, limit int) ([]tags.Summary, error) {
		if err := validateTagFlags(cmd, "name", "service", "organization", "order"); err != nil {
			return nil, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		id, err := resolveTagService(ctx, cmd, opts, service)
		if err != nil {
			return nil, err
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, func(ctx context.Context, page, size int) ([]tags.Summary, error) {
			return tags.NewAPI(c).List(ctx, page, size, queryValue(name), queryValue(id), queryValue(organization), queryValue(order), descending)
		})
	})

	flags := cmd.Flags()
	flags.StringVar(&name, "name", "", "filter by tag name")
	flags.StringVar(&service, "service", "", "filter by service name or identifier")
	registerCompletion(cmd, "service", serviceCompletion(opts))
	flags.StringVar(&organization, "organization", "", "filter by organization identifier")
	flags.StringVar(&order, "order", "", "field to order by")
	flags.BoolVar(&descending, "descending", false, "reverse the sort order")

	return cmd
}

func newCoreTagGetCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[tags.Info]{
		{Name: "name", Value: func(t *tags.Info) string { return t.Name }},
		{Name: "identifier", Value: func(t *tags.Info) string { return t.Identifier }},
		{Name: "service", Value: func(t *tags.Info) string {
			names := make([]string, 0, len(t.Organisations))
			for _, o := range t.Organisations {
				names = append(names, o.Service.Name)
			}
			return strings.Join(names, ", ")
		}},
		{Name: "customer", Value: func(t *tags.Info) string {
			names := make([]string, 0, len(t.Organisations))
			for _, o := range t.Organisations {
				names = append(names, o.Customer.Name)
			}
			return strings.Join(names, ", ")
		}},
	}
	return command.Get(opts, "tag", columns, func(ctx context.Context, cmd *cobra.Command, input string) (tags.Info, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return tags.Info{}, err
		}
		return readInventoryTag(ctx, cmd, tags.NewAPI(c), input)
	})
}

func newCoreTagCreateCommand(opts *globalOptions) *cobra.Command {
	var (
		name         string
		service      string
		organization string
	)

	cmd := command.Create(opts, "tag", tagSummaryColumns(), func(ctx context.Context, cmd *cobra.Command) (tags.Summary, error) {
		if err := validateTagFlags(cmd, "name", "service", "organization"); err != nil {
			return tags.Summary{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return tags.Summary{}, err
		}
		id, err := resolveTagService(ctx, cmd, opts, service)
		if err != nil {
			return tags.Summary{}, err
		}
		return tags.NewAPI(c).Create(ctx, tags.Create{Name: name, ServiceID: id, CustomerID: organization})
	})

	flags := cmd.Flags()
	flags.StringVar(&name, "name", "", "tag name")
	flags.StringVar(&service, "service", "", "service name or identifier the tag belongs to")
	registerCompletion(cmd, "service", serviceCompletion(opts))
	flags.StringVar(&organization, "organization", "", "organization identifier to assign the tag to")

	command.Required(cmd, "name", "service")
	cmd.Example = "  anexia tag create --name production --service IPAM"
	return cmd
}

func tagSummaryColumns() []resource.Column[tags.Summary] {
	return []resource.Column[tags.Summary]{
		{Name: "name", Value: func(t *tags.Summary) string { return t.Name }},
		{Name: "identifier", Value: func(t *tags.Summary) string { return t.Identifier }},
	}
}

func validateTagFlags(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		flag := cmd.Flags().Lookup(name)
		if flag.Changed && strings.TrimSpace(flag.Value.String()) == "" {
			return errmap.Usagef("--%s must not be empty", name)
		}
	}
	return nil
}

func resolveTagService(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	if input == "" {
		return "", nil
	}
	return command.Resolve(ctx, "service", input, func(ctx context.Context) ([]command.Identity, error) { return serviceIdentities(ctx, cmd, opts) })
}

func readInventoryTag(ctx context.Context, cmd *cobra.Command, a tags.API, input string) (tags.Info, error) {
	id, err := command.Resolve(ctx, "tag", input, func(ctx context.Context) ([]command.Identity, error) { return tagIdentities(ctx, cmd, a, input) })
	if err != nil {
		return tags.Info{}, err
	}
	path, err := command.PathID("tag", id)
	if err != nil {
		return tags.Info{}, err
	}
	return a.Get(ctx, path)
}

func newCoreTagDeleteCommand(opts *globalOptions) *cobra.Command {
	var service, serviceID string
	cmd := command.Delete(opts, "tag", false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		if err := validateTagFlags(cmd, "service"); err != nil {
			return command.Identity{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return command.Identity{}, err
		}
		item, err := readInventoryTag(ctx, cmd, tags.NewAPI(c), input)
		if err != nil {
			return command.Identity{}, err
		}
		serviceID = ""
		for _, assignment := range item.Organisations {
			s := assignment.Service
			if s.Identifier == "" || (service != "" && !strings.EqualFold(service, s.Name) && !strings.EqualFold(service, s.Identifier)) {
				continue
			}
			if serviceID != "" && serviceID != s.Identifier {
				return command.Identity{}, errmap.Usagef("tag belongs to multiple matching services; specify --service with a service identifier")
			}
			serviceID = s.Identifier
		}
		if serviceID == "" {
			return command.Identity{}, errmap.Usagef("no matching service assignment for tag %q; check --service", item.Name)
		}
		if _, err := command.PathID("tag", item.Identifier); err != nil {
			return command.Identity{}, err
		}
		return command.Identity{ID: item.Identifier, Name: item.Name}, nil
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return err
		}
		return tags.NewAPI(c).Delete(ctx, pathValue(id), queryValue(serviceID))
	})
	cmd.Flags().StringVar(&service, "service", "", "service name or identifier the tag belongs to")
	registerCompletion(cmd, "service", serviceCompletion(opts))
	return cmd
}

func serviceIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions) ([]command.Identity, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, legacyservice.NewAPI(c).List)
	matches := make([]command.Identity, 0, len(items))
	for _, item := range items {
		matches = append(matches, command.Identity{ID: item.ID, Name: item.Name})
	}
	return matches, err
}

func tagIdentities(ctx context.Context, cmd *cobra.Command, a tags.API, input string) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, func(ctx context.Context, page, limit int) ([]tags.Summary, error) {
		return a.List(ctx, page, limit, queryValue(input), "", "", "", false)
	})
	matches := make([]command.Identity, 0, len(items))
	for _, item := range items {
		matches = append(matches, command.Identity{ID: item.Identifier, Name: item.Name})
	}
	return matches, err
}

func serviceCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		return serviceIdentities(ctx, cmd, opts)
	})
}

func tagCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return tagIdentities(ctx, cmd, tags.NewAPI(c), prefix)
	})
}
