package cli

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/ipam/prefix"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newNetworkPrefixCommand(opts *globalOptions) *cobra.Command {
	get, update, remove := newNetworkPrefixGetCommand(opts), newNetworkPrefixUpdateCommand(opts), newNetworkPrefixDeleteCommand(opts)
	for _, cmd := range []*cobra.Command{get, update, remove} {
		cmd.ValidArgsFunction = firstCompletion(prefixCompletion(opts))
	}
	return resource.Noun("prefix", "prefixes", "Work with Anexia IP prefixes",
		newNetworkPrefixListCommand(opts),
		get,
		newNetworkPrefixCreateCommand(opts),
		update,
		remove,
	)
}

func newNetworkPrefixListCommand(opts *globalOptions) *cobra.Command {
	var search string
	cmd := command.List(opts, "prefixes", prefixSummaryColumns(), func(ctx context.Context, cmd *cobra.Command, limit int) ([]prefix.Summary, error) {
		if cmd.Flags().Changed("search") && strings.TrimSpace(search) == "" {
			return nil, errmap.Usagef("--search must not be empty")
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return listPrefixes(ctx, cmd, prefix.NewAPI(c), limit, search)
	})
	cmd.Flags().StringVar(&search, "search", "", "filter prefixes by search term")
	return cmd
}

func prefixSummaryColumns() []resource.Column[prefix.Summary] {
	return []resource.Column[prefix.Summary]{
		{Name: "name", Value: func(p *prefix.Summary) string { return p.Name }},
		{Name: "identifier", Value: func(p *prefix.Summary) string { return p.ID }},
		{Name: "description", Value: func(p *prefix.Summary) string { return p.CustomerDescription }},
	}
}

func listPrefixes(ctx context.Context, cmd *cobra.Command, api prefix.API, limit int, search string) ([]prefix.Summary, error) {
	return command.Walk(ctx, cmd.ErrOrStderr(), limit, func(ctx context.Context, page, size int) ([]prefix.Summary, error) {
		return api.List(ctx, page, size, search)
	})
}

func prefixPath(ctx context.Context, cmd *cobra.Command, api prefix.API, input string) (string, error) {
	if _, err := netip.ParsePrefix(input); err != nil {
		if _, err := command.PathID("prefix", input); err != nil {
			return "", err
		}
	}

	id, err := command.Resolve(ctx, "prefix", input, func(ctx context.Context) ([]command.Identity, error) { return prefixIdentities(ctx, cmd, api, input) })
	if err != nil {
		return "", err
	}
	return command.PathID("prefix", id)
}

func getPrefix(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (prefix.Info, error) {
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return prefix.Info{}, err
	}
	api := prefix.NewAPI(c)
	path, err := prefixPath(ctx, cmd, api, input)
	if err != nil {
		return prefix.Info{}, err
	}
	return api.Get(ctx, path)
}

func newNetworkPrefixGetCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[prefix.Info]{
		{Name: "name", Value: func(p *prefix.Info) string { return p.Name }},
		{Name: "identifier", Value: func(p *prefix.Info) string { return p.ID }},
		{Name: "version", Value: func(p *prefix.Info) string { return versionValue(p.IPVersion) }},
		{Name: "status", Value: func(p *prefix.Info) string { return p.Status }},
	}
	return command.Get(opts, "prefix", columns, func(ctx context.Context, cmd *cobra.Command, input string) (prefix.Info, error) {
		return getPrefix(ctx, cmd, opts, input)
	})
}

// prefixCreateFlags holds what "prefix create" collects. The Engine takes the
// type as a number; the user types the word.
type prefixCreateFlags struct {
	location        string
	version         int
	size            string
	prefixType      string
	vlan            string
	newVLAN         bool
	vlanDescription string
	createEmpty     bool
	redundancy      bool
	vmProvisioning  bool
	description     string
	organization    string
}

func (f *prefixCreateFlags) register(flags *pflag.FlagSet) {
	flags.StringVar(&f.location, "location", "", "location name, code or identifier")
	flags.IntVar(&f.version, "ip-version", 0, "IP version of the prefix, 4 or 6")
	flags.StringVar(&f.size, "size", "", "prefix length, 0 to 32 for IPv4 or 0 to 128 for IPv6")
	flags.StringVar(&f.prefixType, "type", "", "prefix type, public or private")
	flags.StringVar(&f.vlan, "vlan", "", "name or identifier of an existing VLAN")
	flags.BoolVar(&f.newVLAN, "new-vlan", false, "create a new VLAN for the prefix instead of naming one with --vlan")
	flags.StringVar(&f.vlanDescription, "vlan-description", "", "customer description of the VLAN created with --new-vlan")
	flags.BoolVar(&f.createEmpty, "create-empty", false, "create only the infrastructure addresses (network, broadcast and router for IPv4) instead of every address of the prefix")
	flags.BoolVar(&f.redundancy, "router-redundancy", false, "enable router redundancy")
	flags.BoolVar(&f.vmProvisioning, "vm-provisioning", false, "allow virtual machines to be provisioned into the prefix")
	flags.StringVar(&f.description, "description", "", "customer description")
	flags.StringVar(&f.organization, "organization", "", "organization identifier the prefix belongs to")
}

// payload validates the flags and builds the legacy create body. Every check
// runs before anything is sent, so a usage error never reaches the Engine.
func (f *prefixCreateFlags) payload(flags *pflag.FlagSet) (prefix.Create, error) {
	if strings.TrimSpace(f.location) == "" {
		return prefix.Create{}, errmap.Usagef("--location must not be empty")
	}
	if f.version != 4 && f.version != 6 {
		return prefix.Create{}, errmap.Usagef("--ip-version must be 4 or 6")
	}
	netmask, err := strconv.Atoi(strings.TrimPrefix(f.size, "/"))
	if err != nil || netmask < 0 || netmask > prefixMaxNetmask(f.version) {
		return prefix.Create{}, errmap.Usagef("--size must be between 0 and %d for IPv%d", prefixMaxNetmask(f.version), f.version)
	}
	if flags.Changed("vlan") && strings.TrimSpace(f.vlan) == "" {
		return prefix.Create{}, errmap.Usagef("--vlan must not be empty")
	}
	if flags.Changed("organization") && strings.TrimSpace(f.organization) == "" {
		return prefix.Create{}, errmap.Usagef("--organization must not be empty")
	}

	prefixType, err := prefixTypeValue(f.prefixType)
	if err != nil {
		return prefix.Create{}, err
	}

	if f.vlan != "" && f.newVLAN {
		return prefix.Create{}, errmap.Usagef("--vlan and --new-vlan cannot be combined: attach to an existing VLAN or create one")
	}

	if f.vlan == "" && !f.newVLAN {
		return prefix.Create{}, errmap.Usagef("--vlan or --new-vlan is required: a prefix lives in a VLAN")
	}

	if flags.Changed("vlan-description") && !f.newVLAN {
		return prefix.Create{}, errmap.Usagef("--vlan-description requires --new-vlan: it describes the VLAN created with the prefix")
	}

	return prefix.Create{
		Location:                f.location,
		IPVersion:               f.version,
		Type:                    prefixType,
		NetworkMask:             netmask,
		CreateVLAN:              f.newVLAN,
		CreateEmpty:             f.createEmpty,
		VLANID:                  f.vlan,
		EnableRedundancy:        f.redundancy,
		EnableVMProvisioning:    f.vmProvisioning,
		CustomerDescription:     f.description,
		CustomerVLANDescription: f.vlanDescription,
		Organization:            f.organization,
	}, nil
}

func prefixMaxNetmask(version int) int {
	if version == 6 {
		return 128
	}

	return 32
}

// prefixTypeValue maps the word the user types to the number the Engine takes.
func prefixTypeValue(v string) (int, error) {
	switch v {
	case "":
		return 0, errmap.Usagef("--type is required")
	case "public":
		return prefix.TypePublic, nil
	case "private":
		return prefix.TypePrivate, nil
	default:
		return 0, errmap.Usagef("--type %q must be public or private", v)
	}
}

func newNetworkPrefixCreateCommand(opts *globalOptions) *cobra.Command {
	var f prefixCreateFlags
	var wait *bool
	var timeout *time.Duration
	cmd := command.Create(opts, "prefix", networkCreateColumns(), func(ctx context.Context, cmd *cobra.Command) (networkCreateResult, error) {
		body, err := f.payload(cmd.Flags())
		if err != nil {
			return networkCreateResult{}, err
		}
		if *timeout <= 0 {
			return networkCreateResult{}, errmap.Usagef("--wait-timeout must be greater than zero")
		}
		if err := resolvePrefixCreateReferences(ctx, cmd, opts, &body); err != nil {
			return networkCreateResult{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return networkCreateResult{}, err
		}
		api := prefix.NewAPI(c)
		created, err := api.Create(ctx, body)
		if err != nil {
			return networkCreateResult{}, err
		}
		if !*wait {
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "started creation of prefix %s\n", created.ID)
			return networkCreateResult{object: created, name: created.Name, id: created.ID, description: created.CustomerDescription}, err
		}
		path, err := command.PathID("prefix", created.ID)
		if err != nil {
			return networkCreateResult{}, &networkCreateWaitError{noun: "prefix", id: created.ID, cause: err}
		}
		var info prefix.Info
		err = command.Poll(cmd.Context(), cmd.ErrOrStderr(), "prefix "+created.ID, *timeout, time.Second, func(ctx context.Context) (bool, error) {
			requestCtx, cancel := opts.Context(ctx)
			defer cancel()
			var err error
			info, err = api.Get(requestCtx, path)
			return info.Status == "Active", err
		})
		if err != nil {
			return networkCreateResult{}, &networkCreateWaitError{noun: "prefix", id: created.ID, cause: err}
		}
		return networkCreateResult{object: info, name: info.Name, id: info.ID, description: info.CustomerDescription}, nil
	})
	f.register(cmd.Flags())
	registerCompletion(cmd, "location", locationCompletion(opts))
	registerCompletion(cmd, "vlan", vlanCompletion(opts))
	registerCompletion(cmd, "type", command.CompleteValues("public", "private"))
	registerCompletion(cmd, "ip-version", command.CompleteValues("4", "6"))
	command.Required(cmd, "ip-version", "size", "type")
	opts.requirePlacementLocation(cmd)
	wait, timeout = command.WaitFlags(cmd)
	cmd.Example = "  anexia prefix create --location ANX04 --ip-version 4 --size 24 --type private --vlan VLAN1234 --wait"
	return reportNetworkCreateWaitError(cmd, opts)
}

func resolvePrefixCreateReferences(ctx context.Context, cmd *cobra.Command, opts *globalOptions, body *prefix.Create) error {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return err
	}
	body.Location, err = command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, body.Location)
	if err != nil {
		return err
	}
	if body.VLANID == "" {
		return nil
	}
	path, err := vlanPath(ctx, cmd, sdk.V1().Vlans(), body.VLANID)
	if err != nil {
		return err
	}
	body.VLANID, err = url.PathUnescape(path)
	return err
}

func newNetworkPrefixUpdateCommand(opts *globalOptions) *cobra.Command {
	var description string
	cmd := command.Update(opts, "prefix", prefixSummaryColumns(), func(ctx context.Context, cmd *cobra.Command, input string) (prefix.Summary, error) {
		if err := command.RequireChanges(cmd, "description"); err != nil {
			return prefix.Summary{}, err
		}
		if description == "" {
			return prefix.Summary{}, errmap.Usagef("--description cannot be emptied: the prefix client omits empty descriptions")
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return prefix.Summary{}, err
		}
		api := prefix.NewAPI(c)
		path, err := prefixPath(ctx, cmd, api, input)
		if err != nil {
			return prefix.Summary{}, err
		}
		return api.Update(ctx, path, prefix.Update{CustomerDescription: description})
	})
	cmd.Flags().StringVar(&description, "description", "", "customer description")
	cmd.Example = "  anexia prefix update 192.0.2.0/24 --description 'Frontend subnet'"
	return cmd
}

func newNetworkPrefixDeleteCommand(opts *globalOptions) *cobra.Command {
	return command.Delete(opts, "prefix", true, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		info, err := getPrefix(ctx, cmd, opts, input)
		return command.Identity{ID: info.ID, Name: info.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("prefix", id)
		if err != nil {
			return err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return err
		}
		return prefix.NewAPI(c).Delete(ctx, path)
	})
}

func prefixIdentities(ctx context.Context, cmd *cobra.Command, api prefix.API, input string) ([]command.Identity, error) {
	items, err := listPrefixes(ctx, cmd, api, 0, input)
	ids := make([]command.Identity, 0, len(items))
	for _, p := range items {
		ids = append(ids, command.Identity{ID: p.ID, Name: p.Name})
	}
	return ids, err
}

func prefixCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, input string) ([]command.Identity, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return prefixIdentities(ctx, cmd, prefix.NewAPI(c), input)
	})
}

func kubernetesPrefixCompletion(opts *globalOptions, ipv6 bool) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, input string) ([]command.Identity, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		ids, err := prefixIdentities(ctx, cmd, prefix.NewAPI(c), input)
		filtered := ids[:0]
		for _, item := range ids {
			p, e := netip.ParsePrefix(item.Name)
			if e != nil || p.Addr().Is6() != ipv6 {
				continue
			}
			item.CompleteID = true
			filtered = append(filtered, item)
		}
		return filtered, err
	})
}
