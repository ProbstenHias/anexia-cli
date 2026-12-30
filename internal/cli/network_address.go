package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/anexia/go-anxsdk"
	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/ipam"
	"github.com/spf13/cobra"
	legacyPrefix "go.anx.io/go-anxcloud/pkg/ipam/prefix"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newNetworkAddressCommand(opts *globalOptions) *cobra.Command {
	get, update, remove := addressGet(opts), addressUpdate(opts), addressDelete(opts)
	for _, cmd := range []*cobra.Command{get, update, remove} {
		cmd.ValidArgsFunction = firstCompletion(addressCompletion(opts))
	}
	return resource.Noun("address", "addresses", "Work with Anexia IP addresses", addressList(opts), get, addressCreate(opts), update, remove, addressReserve(opts))
}

func versionValue(version int) string {
	if version == 0 {
		return ""
	}
	return strconv.Itoa(version)
}

func addressList(opts *globalOptions) *cobra.Command {
	var filter ipam.AddressFilteredParams
	var version int
	var private bool
	var role string
	cmd := command.List(opts, "addresses", vlanColumns(func(a *ipam.AddressListItem) string { return a.Name }, func(a *ipam.AddressListItem) string { return a.Identifier }, func(a *ipam.AddressListItem) string { return a.DescriptionCustomer }), func(ctx context.Context, cmd *cobra.Command, limit int) ([]ipam.AddressListItem, error) {
		if err := addressNonempty(cmd, "search", "prefix", "vlan", "role", "status", "location", "organization", "rdns"); err != nil {
			return nil, err
		}
		request := filter
		var err error
		request.Version, err = addressVersion(cmd, version)
		if err != nil {
			return nil, err
		}
		if cmd.Flags().Changed("private") {
			request.Private = &private
		}
		if role != "" {
			request.Role, err = parseAddressRole(role)
			if err != nil {
				return nil, err
			}
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		request.Location, request.Vlan, request.Prefix, err = addressReferences(ctx, cmd, opts, sdk, request.Location, request.Vlan, request.Prefix)
		if err != nil {
			return nil, err
		}
		api := sdk.V1().Ipam().Addresses()
		if request != (ipam.AddressFilteredParams{Search: request.Search}) {
			return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(api.ListFilteredPageFetcher(request)))
		}
		// The unfiltered endpoint accepts large pages; the filtered one times out on them.
		return command.WalkPages(ctx, cmd.ErrOrStderr(), limit, 1000, command.SDKPage(api.ListPageFetcher(ipam.AddressListParams{Search: request.Search})))
	})
	flags := cmd.Flags()
	flags.StringVar(&filter.Search, "search", "", "filter by search term")
	flags.StringVar(&filter.Prefix, "prefix", "", "prefix CIDR or identifier")
	registerCompletion(cmd, "prefix", prefixCompletion(opts))
	flags.StringVar(&filter.Vlan, "vlan", "", "VLAN name or identifier")
	registerCompletion(cmd, "vlan", vlanCompletion(opts))
	flags.StringVar(&filter.Location, "location", "", "location code, name or identifier")
	registerCompletion(cmd, "location", locationCompletion(opts))
	flags.StringVar(&filter.OrganizationIdentifier, "organization", "", "organization identifier")
	flags.StringVar(&filter.Status, "status", "", "address status")
	flags.StringVar(&filter.RdnsName, "rdns", "", "reverse DNS name")
	flags.StringVar(&role, "role", "", "address role")
	registerCompletion(cmd, "role", command.CompleteValues("default", "reserved", "gateway", "router"))
	flags.IntVar(&version, "ip-version", 0, "IP version, 4 or 6")
	registerCompletion(cmd, "ip-version", command.CompleteValues("4", "6"))
	flags.BoolVar(&private, "private", false, "filter by private or public address")
	return cmd
}

func addressNonempty(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		flag := cmd.Flags().Lookup(name)
		if flag.Changed && strings.TrimSpace(flag.Value.String()) == "" {
			return errmap.Usagef("--%s must not be empty", name)
		}
	}
	return nil
}

func addressVersion(cmd *cobra.Command, version int) (*ipam.AddressVersion, error) {
	if !cmd.Flags().Changed("ip-version") {
		return nil, nil
	}
	if version != 4 && version != 6 {
		return nil, errmap.Usagef("--ip-version must be 4 or 6")
	}
	value := ipam.AddressVersion(version)
	return &value, nil
}

func parseAddressRole(input string) (ipam.AddressRole, error) {
	for _, role := range []ipam.AddressRole{ipam.AddressRoleDefault, ipam.AddressRoleReserved, ipam.AddressRoleGateway, ipam.AddressRoleRouter} {
		if strings.EqualFold(input, string(role)) {
			return role, nil
		}
	}
	return "", errmap.Usagef("--role must be default, reserved, gateway or router")
}

func addressReferences(ctx context.Context, cmd *cobra.Command, opts *globalOptions, sdk *anxsdk.Client, location, vlan, prefix string) (locationID, vlanID, prefixID string, resolveErr error) {
	var err error
	if location != "" {
		location, err = command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, location)
		if err != nil {
			return "", "", "", err
		}
	}
	if vlan != "" {
		path, err := vlanPath(ctx, cmd, sdk.V1().Vlans(), vlan)
		if err != nil {
			return "", "", "", err
		}
		vlan, err = url.PathUnescape(path)
		if err != nil {
			return "", "", "", err
		}
	}
	if prefix != "" {
		client, err := opts.Client(cmd.Flags())
		if err != nil {
			return "", "", "", err
		}
		path, err := prefixPath(ctx, cmd, legacyPrefix.NewAPI(client), prefix)
		if err != nil {
			return "", "", "", err
		}
		prefix, err = url.PathUnescape(path)
		if err != nil {
			return "", "", "", err
		}
	}
	return location, vlan, prefix, nil
}

func addressPath(ctx context.Context, cmd *cobra.Command, api ipam.AddressAPI, input string) (string, error) {
	if _, err := command.PathID("address", input); err != nil {
		return "", err
	}
	if ip, err := netip.ParseAddr(input); err == nil && ip.Zone() == "" {
		input = ip.String()
	}
	id, err := command.Resolve(ctx, "address", input, func(ctx context.Context) ([]command.Identity, error) { return addressIdentities(ctx, cmd, api, input) })
	if err != nil {
		return "", err
	}
	return command.PathID("address", id)
}

func readAddress(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (ipam.AddressGetResponse, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return ipam.AddressGetResponse{}, err
	}
	api := sdk.V1().Ipam().Addresses()
	path, err := addressPath(ctx, cmd, api, input)
	if err != nil {
		return ipam.AddressGetResponse{}, err
	}
	return api.Get(ctx, path)
}

func addressDetailsColumns() []resource.Column[ipam.AddressGetResponse] {
	columns := vlanColumns(func(a *ipam.AddressGetResponse) string { return a.Name }, func(a *ipam.AddressGetResponse) string { return a.Identifier }, func(a *ipam.AddressGetResponse) string { return a.DescriptionCustomer })
	return append(columns, resource.Column[ipam.AddressGetResponse]{Name: "status", Value: func(a *ipam.AddressGetResponse) string { return a.Status }})
}

func addressGet(opts *globalOptions) *cobra.Command {
	return command.Get(opts, "address", addressDetailsColumns(), func(ctx context.Context, cmd *cobra.Command, input string) (ipam.AddressGetResponse, error) {
		return readAddress(ctx, cmd, opts, input)
	})
}

func addressDelete(opts *globalOptions) *cobra.Command {
	return command.Delete(opts, "address", true, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		a, err := readAddress(ctx, cmd, opts, input)
		return command.Identity{ID: a.Identifier, Name: a.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("address", id)
		if err != nil {
			return err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		return sdk.V1().Ipam().Addresses().Delete(ctx, path)
	})
}

func addressCreate(opts *globalOptions) *cobra.Command {
	var request ipam.AddressCreateRequest
	var role string
	var wait *bool
	var timeout *time.Duration
	cmd := command.Create(opts, "address", networkCreateColumns(), func(ctx context.Context, cmd *cobra.Command) (networkCreateResult, error) {
		body := request
		if err := addressNonempty(cmd, "prefix"); err != nil {
			return networkCreateResult{}, err
		}
		if ip, err := netip.ParseAddr(body.Name); err != nil || ip.Zone() != "" {
			return networkCreateResult{}, errmap.Usagef("--address must be an IP address")
		}
		if *timeout <= 0 {
			return networkCreateResult{}, errmap.Usagef("--wait-timeout must be greater than zero")
		}
		var err error
		body.Role, err = parseAddressRole(role)
		if err != nil {
			return networkCreateResult{}, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return networkCreateResult{}, err
		}
		_, _, body.Prefix, err = addressReferences(ctx, cmd, opts, sdk, "", "", body.Prefix)
		if err != nil {
			return networkCreateResult{}, err
		}
		api := sdk.V1().Ipam().Addresses()
		created, err := api.Create(ctx, body)
		if err != nil {
			return networkCreateResult{}, err
		}
		if !*wait {
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "started creation of address %s\n", created.Identifier)
			var description string
			if created.DescriptionCustomer != nil {
				description = *created.DescriptionCustomer
			}
			return networkCreateResult{object: created, name: created.Name, id: created.Identifier, description: description}, err
		}
		path, err := command.PathID("address", created.Identifier)
		if err != nil {
			return networkCreateResult{}, &networkCreateWaitError{noun: "address", id: created.Identifier, cause: err}
		}
		var requestedRDNS *string
		if body.RdnsName != "" {
			requestedRDNS = &body.RdnsName
		}
		var a ipam.AddressGetResponse
		err = command.Poll(cmd.Context(), cmd.ErrOrStderr(), "address "+created.Identifier, *timeout, time.Second, func(ctx context.Context) (bool, error) {
			requestCtx, cancel := opts.Context(ctx)
			defer cancel()
			var err error
			a, err = api.Get(requestCtx, path)
			return a.Status == "Inactive", err
		})
		if err != nil {
			return networkCreateResult{}, &networkCreateWaitError{noun: "address", id: created.Identifier, cause: err}
		}
		return networkCreateResult{object: a, name: a.Name, id: a.Identifier, description: a.DescriptionCustomer}, warnAddressRDNS(cmd.ErrOrStderr(), "created", a.Identifier, requestedRDNS, a.RdnsName)
	})
	flags := cmd.Flags()
	flags.StringVar(&request.Prefix, "prefix", "", "prefix CIDR or identifier")
	registerCompletion(cmd, "prefix", prefixCompletion(opts))
	flags.StringVar(&request.Name, "address", "", "IP address to create")
	flags.StringVar(&request.DescriptionCustomer, "description", "", "customer description")
	flags.StringVar(&request.RdnsName, "rdns", "", "reverse DNS name")
	flags.StringVar(&role, "role", "default", "address role")
	registerCompletion(cmd, "role", command.CompleteValues("default", "reserved", "gateway", "router"))
	command.Required(cmd, "prefix", "address")
	wait, timeout = command.WaitFlags(cmd)
	cmd.Example = "  anexia address create --prefix 192.0.2.0/24 --address 192.0.2.10"
	return reportNetworkCreateWaitError(cmd, opts)
}

func addressUpdate(opts *globalOptions) *cobra.Command {
	var description, rdns, role string
	cmd := command.Update(opts, "address", addressDetailsColumns(), func(ctx context.Context, cmd *cobra.Command, input string) (ipam.AddressGetResponse, error) {
		if err := command.RequireChanges(cmd, "description", "rdns", "role"); err != nil {
			return ipam.AddressGetResponse{}, err
		}
		var body ipam.AddressUpdateRequest
		if cmd.Flags().Changed("description") {
			body.DescriptionCustomer = &description
		}
		if cmd.Flags().Changed("rdns") {
			body.RdnsName = &rdns
		}
		if cmd.Flags().Changed("role") {
			value, err := parseAddressRole(role)
			if err != nil {
				return ipam.AddressGetResponse{}, err
			}
			body.Role = &value
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return ipam.AddressGetResponse{}, err
		}
		api := sdk.V1().Ipam().Addresses()
		path, err := addressPath(ctx, cmd, api, input)
		if err != nil {
			return ipam.AddressGetResponse{}, err
		}
		if _, err := anx.UpdateAddress(ctx, api, path, body); err != nil {
			return ipam.AddressGetResponse{}, err
		}
		readCtx, cancel := opts.Context(cmd.Context())
		defer cancel()
		address, err := api.Get(readCtx, path)
		if err != nil {
			return ipam.AddressGetResponse{}, fmt.Errorf("update was applied, but reading the address back failed: %w", err)
		}
		return address, warnAddressRDNS(cmd.ErrOrStderr(), "updated", address.Identifier, body.RdnsName, address.RdnsName)
	})
	cmd.Flags().StringVar(&description, "description", "", "customer description; empty clears it")
	cmd.Flags().StringVar(&rdns, "rdns", "", "reverse DNS name; empty clears it")
	cmd.Flags().StringVar(&role, "role", "", "address role")
	registerCompletion(cmd, "role", command.CompleteValues("default", "reserved", "gateway", "router"))
	cmd.Example = "  anexia address update 192.0.2.10 --rdns web.example.com"
	return cmd
}

func warnAddressRDNS(notices io.Writer, action, id string, requested, actual *string) error {
	if requested == nil {
		return nil
	}
	var current string
	if actual != nil {
		current = *actual
	}
	if strings.EqualFold(strings.TrimSuffix(*requested, "."), strings.TrimSuffix(current, ".")) {
		return nil
	}
	_, err := fmt.Fprintf(notices, "warning: address %s was %s, but its reverse DNS name is %q instead of %q\n", id, action, current, *requested)
	return err
}

func addressReserve(opts *globalOptions) *cobra.Command {
	columns := []string{"address", "identifier", "prefix"}
	var location, vlan, prefix string
	var count, version int
	var duration time.Duration
	var ips []string
	cmd := &cobra.Command{Use: "reserve", Short: "Reserve random or specific addresses", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := addressNonempty(cmd, "location", "vlan", "prefix"); err != nil {
			return err
		}
		if count < 1 {
			return errmap.Usagef("--count must be at least 1")
		}
		ver, err := addressVersion(cmd, version)
		if err != nil {
			return err
		}
		var seconds *int
		if cmd.Flags().Changed("for") {
			if duration < time.Second || duration%time.Second != 0 {
				return errmap.Usagef("--for must be a positive whole number of seconds")
			}
			value := int(duration / time.Second)
			seconds = &value
		}
		if cmd.Flags().Changed("ip") {
			if len(ips) == 0 {
				return errmap.Usagef("--ip must not be empty")
			}
			for _, ip := range ips {
				if addr, err := netip.ParseAddr(ip); err != nil || addr.Zone() != "" {
					return errmap.Usagef("--ip %q is not an IP address", ip)
				}
			}
			if cmd.Flags().Changed("count") || cmd.Flags().Changed("prefix") || ver != nil {
				return errmap.Usagef("--ip cannot be combined with --count, --prefix or --ip-version")
			}
		}
		w, err := opts.Writer(cmd.OutOrStdout())
		if err != nil {
			return err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		locationID, vlanID, prefixID, err := addressReferences(ctx, cmd, opts, sdk, location, vlan, prefix)
		if err != nil {
			return opts.Fail(err)
		}
		api := sdk.V1().Ipam().Addresses()
		var result paging.PagedResponse[ipam.AddressReserveResponseItem]
		if len(ips) > 0 {
			result, err = api.ReserveSpecific(ctx, ipam.AddressReserveSpecificRequest{LocationIdentifier: locationID, VlanIdentifier: vlanID, Ips: ips, ReservationPeriod: seconds})
		} else {
			body := ipam.AddressReserveRandomRequest{LocationIdentifier: locationID, VlanIdentifier: vlanID, Count: count, IPVersion: ver, ReservationPeriod: seconds}
			if prefixID != "" {
				body.PrefixIdentifier = &prefixID
			}
			result, err = api.ReserveRandom(ctx, body)
		}
		if err != nil {
			return opts.Fail(fmt.Errorf("reserving addresses: %w", err))
		}
		if len(result.Data) == 0 {
			return errors.New("reserving addresses: the Engine returned no addresses")
		}
		if w.Format().Structured() {
			return w.Object(result)
		}
		return resource.RenderList(cmd, w, "reserved addresses", result.Data, columns, func(a *ipam.AddressReserveResponseItem) []string { return []string{a.Text, a.Identifier, a.Prefix} })
	}}
	flags := cmd.Flags()
	flags.StringVar(&location, "location", "", "location code, name or identifier")
	registerCompletion(cmd, "location", locationCompletion(opts))
	flags.StringVar(&vlan, "vlan", "", "VLAN name or identifier")
	registerCompletion(cmd, "vlan", vlanCompletion(opts))
	flags.StringVar(&prefix, "prefix", "", "prefix CIDR or identifier")
	registerCompletion(cmd, "prefix", prefixCompletion(opts))
	flags.IntVar(&count, "count", 1, "number of random addresses")
	flags.IntVar(&version, "ip-version", 0, "IP version, 4 or 6")
	registerCompletion(cmd, "ip-version", command.CompleteValues("4", "6"))
	flags.DurationVar(&duration, "for", 0, "reservation duration, such as 30m")
	flags.StringSliceVar(&ips, "ip", nil, "specific IP addresses to reserve (repeat or comma-separate)")
	command.Required(cmd, "vlan")
	opts.requirePlacementLocation(cmd)
	cmd.Example = "  anexia address reserve --location ANX04 --vlan VLAN1234 --count 2"
	return output.Selectable(cmd, true, columns...)
}

func addressIdentities(ctx context.Context, cmd *cobra.Command, api ipam.AddressAPI, input string) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(api.ListPageFetcher(ipam.AddressListParams{Search: input})))
	ids := make([]command.Identity, 0, len(items))
	for _, a := range items {
		name := a.Name
		if ip, err := netip.ParseAddr(name); err == nil {
			name = ip.String()
		}
		ids = append(ids, command.Identity{ID: a.Identifier, Name: name})
	}
	return ids, err
}

func addressCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, input string) ([]command.Identity, error) {
		c, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return addressIdentities(ctx, cmd, c.V1().Ipam().Addresses(), input)
	})
}
