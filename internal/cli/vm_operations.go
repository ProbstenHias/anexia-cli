package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"
	"go.anx.io/go-anxcloud/pkg/vsphere/info"
	"go.anx.io/go-anxcloud/pkg/vsphere/powercontrol"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/vm"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

// virtualMachine is one result of the Engine's VM search. go-anxcloud's own
// search client is not used, because it cannot page and ignores 4xx statuses.
type virtualMachine struct {
	Identifier   string `json:"identifier" anxcloud:"identifier"`
	Name         string `json:"name"`
	LocationCode string `json:"location_code"`
	LocationName string `json:"location_name"`
	PrimaryIPv4  string `json:"ip_v4_primary"`
	PrimaryIPv6  string `json:"ip_v6_primary"`
	OSName       string `json:"os_name"`
	OSFamily     string `json:"os_family"`
	Tags         string `json:"tags"`
	CreatedAt    string `json:"created_at"`
	searchTags   string
}

// GetIdentifier returns the VM identifier.
func (v *virtualMachine) GetIdentifier(context.Context) (string, error) {
	return v.Identifier, nil
}

// EndpointURL selects the VM search or deprovisioning endpoint.
func (v *virtualMachine) EndpointURL(ctx context.Context) (*url.URL, error) {
	op, err := types.OperationFromContext(ctx)
	if err != nil {
		return nil, err
	}
	switch op {
	case types.OperationList:
		if v.searchTags != "" {
			return &url.URL{Path: "/api/vsphere/v1/search/by_tags.json", RawQuery: url.Values{"tags": {v.searchTags}}.Encode()}, nil
		}
		// The Engine matches whole names. An empty term with wildcards matches every VM.
		return &url.URL{
			Path:     "/api/vsphere/v1/search/by_name.json",
			RawQuery: url.Values{"name": {"%" + v.Name + "%"}}.Encode(),
		}, nil
	default:
		return nil, api.ErrOperationNotSupported
	}
}

func newVMList(opts *globalOptions) *cobra.Command {
	var name, tag, location string
	columns := []resource.Column[virtualMachine]{
		{Name: "name", Value: func(v *virtualMachine) string { return v.Name }},
		{Name: "location", Value: func(v *virtualMachine) string { return v.LocationCode }},
		{Name: "ipv4", Value: func(v *virtualMachine) string { return v.PrimaryIPv4 }},
		{Name: "tags", Value: func(v *virtualMachine) string { return v.Tags }},
		{Name: "identifier", Value: func(v *virtualMachine) string { return v.Identifier }},
	}
	cmd := command.List(opts, "VMs", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]virtualMachine, error) {
		for _, filter := range []struct{ flag, value string }{{"name", name}, {"tag", tag}, {"location", location}} {
			if cmd.Flags().Changed(filter.flag) && strings.TrimSpace(filter.value) == "" {
				return nil, errmap.Usagef("--%s must not be empty", filter.flag)
			}
		}
		if location == "" {
			return listVMs(ctx, cmd, opts, name, tag, limit)
		}
		return listVMsAt(ctx, cmd, opts, location, name, tag, limit)
	})
	cmd.Flags().StringVar(&name, "name", "", "match part of the VM name, ignoring case")
	cmd.Flags().StringVar(&tag, "tag", "", "match a tag")
	cmd.Flags().StringVar(&location, "location", "", "location code, name or ID")
	registerCompletion(cmd, "location", locationCompletion(opts))
	cmd.MarkFlagsMutuallyExclusive("name", "tag")
	cmd.Example = "  anexia vm list --columns name,location\n  anexia vm list -o json --query '.[].name'"
	return cmd
}

// listVMsAt filters here because the Engine's VM search cannot filter by location.
// It compares codes, because the VM search names locations differently than the location list.
func listVMsAt(ctx context.Context, cmd *cobra.Command, opts *globalOptions, location, name, tag string, limit int) ([]virtualMachine, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, err
	}
	locations, err := listLocations(ctx, cmd, sdk, 0)
	if err != nil {
		return nil, fmt.Errorf("listing locations: %w", err)
	}
	id, err := resolveLocation(ctx, locations, location)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(locations, func(l core.LocationListItem) bool { return strings.EqualFold(l.Identifier, id) })
	if at < 0 {
		return nil, fmt.Errorf("location %q: %w", location, api.ErrNotFound)
	}
	if locations[at].Code == "" {
		return nil, fmt.Errorf("location %q has no code to filter VMs by", location)
	}
	items, err := listVMs(ctx, cmd, opts, name, tag, 0)
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(v virtualMachine) bool { return !strings.EqualFold(v.LocationCode, locations[at].Code) })
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func listVMs(ctx context.Context, cmd *cobra.Command, opts *globalOptions, name, tag string, limit int) ([]virtualMachine, error) {
	a, err := opts.API(cmd.Flags())
	if err != nil {
		return nil, err
	}
	filter := &virtualMachine{Name: name, searchTags: tag}
	return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[virtualMachine](a, filter))
}

func vmPath(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (string, error) {
	id, err := command.Resolve(ctx, "VM", input, func(ctx context.Context) ([]command.Identity, error) { return vmIdentities(ctx, cmd, opts, input) })
	if err != nil {
		return "", err
	}
	return command.PathID("VM", id)
}

type vmDetails struct {
	info.Info
	PowerState powercontrol.State `json:"power_state" yaml:"power_state"`
}

func newVMGet(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[vmDetails]{
		{Name: "name", Value: func(v *vmDetails) string { return v.Name }},
		{Name: "location", Value: func(v *vmDetails) string { return v.LocationCode }},
		{Name: "power state", Value: func(v *vmDetails) string { return strings.TrimPrefix(string(v.PowerState), "VM_POWER_STATE_") }},
		{Name: "identifier", Value: func(v *vmDetails) string { return v.Identifier }},
	}
	return command.Get(opts, "VM", columns, func(ctx context.Context, cmd *cobra.Command, input string) (vmDetails, error) {
		id, err := vmPath(ctx, cmd, opts, input)
		if err != nil {
			return vmDetails{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return vmDetails{}, err
		}
		item, err := info.NewAPI(c).Get(ctx, id)
		if err != nil {
			return vmDetails{}, err
		}
		state, err := powercontrol.NewAPI(c).Get(ctx, id)
		return vmDetails{Info: item, PowerState: state}, err
	})
}

func newVMDelete(opts *globalOptions) *cobra.Command {
	var delayed bool
	cmd := command.Delete(opts, "VM", true, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		id, err := vmPath(ctx, cmd, opts, input)
		if err != nil {
			return command.Identity{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return command.Identity{}, err
		}
		item, err := info.NewAPI(c).Get(ctx, id)
		return command.Identity{ID: item.Identifier, Name: item.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("VM", id)
		if err != nil {
			return err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return err
		}
		result, err := vm.NewAPI(c).Deprovision(ctx, path, delayed)
		if err != nil {
			return err
		}
		if strings.TrimSpace(result.Identifier) == "" {
			return errors.New("the Engine did not start deletion; a deletion may already be scheduled for this VM")
		}
		if delayed && result.DeleteWillBeExecutedAt != "" {
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "VM will be deleted at %s\n", result.DeleteWillBeExecutedAt)
			return err
		}
		return nil
	})
	cmd.Flags().BoolVar(&delayed, "delayed", false, "delete after the Engine's 24-hour delay")
	return cmd
}

func vmIdentities(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) ([]command.Identity, error) {
	items, err := listVMs(ctx, cmd, opts, input, "", 0)
	matches := make([]command.Identity, 0, len(items))
	for i := range items {
		item := &items[i]
		matches = append(matches, command.Identity{ID: item.Identifier, Name: item.Name})
	}
	return matches, err
}

func vmCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, prefix string) ([]command.Identity, error) {
		items, err := vmIdentities(ctx, cmd, opts, prefix)
		if err != nil || prefix == "" || len(prefix) > 32 || strings.Trim(prefix, "0123456789abcdefABCDEF") != "" {
			return items, err
		}
		for _, item := range items {
			if strings.HasPrefix(strings.ToLower(item.Name), strings.ToLower(prefix)) {
				return items, nil
			}
		}
		return vmIdentities(ctx, cmd, opts, "")
	})
}
