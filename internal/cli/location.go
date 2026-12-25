package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/anexia/go-anxsdk"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/anexia/go-anxsdk/v1/vsphere"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type locationDetails struct {
	core.LocationListItem
	AvailabilityZones []vsphere.AvailabilityZone `json:"availability_zones,omitempty"`
	DiskTypes         []vsphere.DiskTypeResponse `json:"disk_types,omitempty"`
}

func newLocationCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[core.LocationListItem]{
		{Name: "name", Value: func(l *core.LocationListItem) string { return l.Name }},
		{Name: "code", Value: func(l *core.LocationListItem) string { return l.Code }},
		{Name: "identifier", Value: func(l *core.LocationListItem) string { return l.Identifier }},
		{Name: "country", Value: func(l *core.LocationListItem) string { return optionalText(l.Country) }},
		{Name: "city", Value: func(l *core.LocationListItem) string { return optionalText(l.CityCode) }},
	}
	list := command.List(opts, "locations", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]core.LocationListItem, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return listLocations(ctx, cmd, sdk, limit)
	})
	var details []resource.Column[locationDetails]
	for _, c := range columns {
		details = append(details, resource.Column[locationDetails]{Name: c.Name, Value: func(l *locationDetails) string { return c.Value(&l.LocationListItem) }})
	}
	details = append(details,
		resource.Column[locationDetails]{Name: "availability zones", Value: func(l *locationDetails) string {
			var names []string
			for _, z := range l.AvailabilityZones {
				names = append(names, z.Name)
			}
			return strings.Join(names, ", ")
		}},
		resource.Column[locationDetails]{Name: "disk types", Value: func(l *locationDetails) string {
			var types []string
			for _, d := range l.DiskTypes {
				types = append(types, d.StorageType)
			}
			return strings.Join(types, ", ")
		}},
	)
	get := command.Get(opts, "location", details, func(ctx context.Context, cmd *cobra.Command, input string) (locationDetails, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return locationDetails{}, err
		}
		return getLocation(ctx, cmd, sdk, input)
	})
	get.ValidArgsFunction = firstCompletion(locationCompletion(opts))
	return resource.Noun("location", "locations", "Work with Anexia locations", list, get)
}

func optionalText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func listLocations(ctx context.Context, cmd *cobra.Command, sdk *anxsdk.Client, limit int) ([]core.LocationListItem, error) {
	fetch := sdk.V1().Core().Locations().ListPageFetcher(core.LocationListParams{})
	return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(fetch))
}

func resolveLocation(ctx context.Context, items []core.LocationListItem, input string) (string, error) {
	return command.Resolve(ctx, "location", input, func(context.Context) ([]command.Identity, error) {
		return locationIdentities(items), nil
	})
}

func getLocation(ctx context.Context, cmd *cobra.Command, sdk *anxsdk.Client, input string) (locationDetails, error) {
	// The SDK only lists core locations, so even a known ID needs the list to load its details.
	items, err := listLocations(ctx, cmd, sdk, 0)
	if err != nil {
		return locationDetails{}, err
	}
	id, err := resolveLocation(ctx, items, input)
	if err != nil {
		return locationDetails{}, err
	}
	for _, l := range items {
		if strings.EqualFold(l.Identifier, id) {
			details, err := enrichLocation(ctx, cmd, sdk, &l)
			// Tokens without vSphere access can still read the core location.
			if code := errmap.ExitCode(err); code == errmap.ExitAuth || code == errmap.ExitUsage {
				_, err = fmt.Fprintln(cmd.ErrOrStderr(), "warning: could not read the vSphere data of this location; availability zones and disk types may be missing")
			}
			return details, err
		}
	}
	return locationDetails{}, api.ErrNotFound
}

func enrichLocation(ctx context.Context, cmd *cobra.Command, sdk *anxsdk.Client, l *core.LocationListItem) (locationDetails, error) {
	result := locationDetails{LocationListItem: *l}
	if l.Code == "" {
		return result, nil
	}
	id, err := command.VSphereLocation(ctx, cmd.ErrOrStderr(), sdk, l.Code)
	if errmap.IsNotFound(err) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("resolving vSphere location: %w", err)
	}
	id, err = command.PathID("vSphere location", id)
	if err != nil {
		return result, err
	}
	provisioning := sdk.V1().VSphere().Provisioning()
	result.AvailabilityZones, err = provisioning.ListAvailabilityZones(ctx, id)
	if err != nil {
		return result, fmt.Errorf("listing availability zones: %w", err)
	}
	result.DiskTypes, err = provisioning.GetDiskTypes(ctx, id)
	if err != nil {
		return result, fmt.Errorf("listing disk types: %w", err)
	}
	return result, nil
}

func locationIdentities(items []core.LocationListItem) []command.Identity {
	identities := make([]command.Identity, 0, len(items))
	for _, l := range items {
		identities = append(identities, command.Identity{ID: l.Identifier, Name: l.Name, Code: l.Code})
	}
	return identities
}

func locationCompletion(opts *globalOptions) cobra.CompletionFunc {
	return coreLocationCompletion(opts, false)
}

func coreLocationCompletion(opts *globalOptions, idsOnly bool) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := listLocations(ctx, cmd, sdk, 0)
		identities := locationIdentities(items)
		for i := range identities {
			identities[i].CompleteID = idsOnly
		}
		return identities, err
	})
}

func provisioningLocationCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return command.VSphereLocationIdentities(ctx, cmd.ErrOrStderr(), sdk)
	})
}
