package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	v1 "github.com/anexia/go-anxsdk/v1"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newNetworkCommands(opts *globalOptions) []*cobra.Command {
	return []*cobra.Command{newVLANCommand(opts), newNetworkPrefixCommand(opts), newNetworkAddressCommand(opts)}
}

func newVLANCommand(opts *globalOptions) *cobra.Command {
	get, update, remove := newVLANGet(opts), newVLANUpdate(opts), newVLANDelete(opts)
	for _, cmd := range []*cobra.Command{get, update, remove} {
		cmd.ValidArgsFunction = firstCompletion(vlanCompletion(opts))
	}
	return resource.Noun("vlan", "vlans", "Work with Anexia VLANs",
		newVLANList(opts), get, newVLANCreate(opts), update, remove,
	)
}

func vlanColumns[T any](name, id, description func(*T) string) []resource.Column[T] {
	return []resource.Column[T]{{Name: "name", Value: name}, {Name: "identifier", Value: id}, {Name: "description", Value: description}}
}

func newVLANList(opts *globalOptions) *cobra.Command {
	var status, location string
	columns := vlanColumns(func(v *v1.VlanListItem) string { return v.Name }, func(v *v1.VlanListItem) string { return v.Identifier }, func(v *v1.VlanListItem) string { return v.DescriptionCustomer })
	cmd := command.List(opts, "VLANs", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]v1.VlanListItem, error) {
		if status == "" && cmd.Flags().Changed("status") {
			return nil, errmap.Usagef("--status must not be empty")
		}
		if location == "" && cmd.Flags().Changed("location") {
			return nil, errmap.Usagef("--location must not be empty")
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		vlans := sdk.V1().Vlans()
		fetch := vlans.ListPageFetcher(v1.VlanListParams{})
		if status != "" || location != "" {
			params := v1.VlanFilteredParams{Status: status}
			if location != "" {
				params.LocationIdentifier, err = command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, location)
				if err != nil {
					return nil, err
				}
			}
			fetch = vlans.ListFilteredPageFetcher(params)
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(fetch))
	})
	cmd.Flags().StringVar(&status, "status", "", "filter VLANs by status")
	cmd.Flags().StringVar(&location, "location", "", "filter by location name, code or identifier")
	registerCompletion(cmd, "location", locationCompletion(opts))
	return cmd
}

func newVLANGet(opts *globalOptions) *cobra.Command {
	columns := vlanColumns(func(v *v1.VlanGetResponse) string { return v.Name }, func(v *v1.VlanGetResponse) string { return v.Identifier }, func(v *v1.VlanGetResponse) string { return v.DescriptionCustomer })
	columns = append(columns,
		resource.Column[v1.VlanGetResponse]{Name: "status", Value: func(v *v1.VlanGetResponse) string { return v.Status }},
		resource.Column[v1.VlanGetResponse]{Name: "location", Value: vlanLocation},
	)
	return command.Get(opts, "VLAN", columns, func(ctx context.Context, cmd *cobra.Command, input string) (v1.VlanGetResponse, error) {
		return getVLAN(ctx, cmd, opts, input)
	})
}

func vlanLocation(v *v1.VlanGetResponse) string {
	if len(v.Locations) == 0 {
		return ""
	}
	l := v.Locations[0]
	for _, value := range []string{l.Code, l.Name, l.Identifier} {
		if value != "" {
			return value
		}
	}
	return ""
}

func getVLAN(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string) (v1.VlanGetResponse, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return v1.VlanGetResponse{}, err
	}
	vlans := sdk.V1().Vlans()
	id, err := vlanPath(ctx, cmd, vlans, input)
	if err != nil {
		return v1.VlanGetResponse{}, err
	}
	return vlans.Get(ctx, id)
}

func newVLANCreate(opts *globalOptions) *cobra.Command {
	var payload v1.VlanCreateRequest
	var location string
	columns := vlanColumns(func(v *v1.VlanCreateResponse) string { return v.Name }, func(v *v1.VlanCreateResponse) string { return v.Identifier }, func(v *v1.VlanCreateResponse) string { return v.DescriptionCustomer })
	cmd := command.Create(opts, "VLAN", columns, func(ctx context.Context, cmd *cobra.Command) (v1.VlanCreateResponse, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return v1.VlanCreateResponse{}, err
		}
		request := payload
		request.LocationIdentifier, err = command.CoreLocation(ctx, cmd.ErrOrStderr(), sdk, location)
		if err != nil {
			return v1.VlanCreateResponse{}, err
		}
		return sdk.V1().Vlans().Create(ctx, request)
	})
	cmd.Flags().StringVar(&location, "location", "", "location name, code or identifier")
	registerCompletion(cmd, "location", locationCompletion(opts))
	cmd.Flags().StringVar(&payload.DescriptionCustomer, "description", "", "customer description")
	cmd.Flags().BoolVar(&payload.VMProvisioning, "vm-provisioning", false, "allow VM provisioning")
	opts.requirePlacementLocation(cmd)
	cmd.Example = "  anexia vlan create --location ANX04 --description 'Frontend network'"
	return cmd
}

func newVLANUpdate(opts *globalOptions) *cobra.Command {
	var description string
	var vmProvisioning bool
	columns := vlanColumns(func(v *v1.VlanUpdateResponse) string { return v.Name }, func(v *v1.VlanUpdateResponse) string { return v.Identifier }, func(v *v1.VlanUpdateResponse) string { return v.DescriptionCustomer })
	cmd := command.Update(opts, "VLAN", columns, func(ctx context.Context, cmd *cobra.Command, input string) (v1.VlanUpdateResponse, error) {
		if err := command.RequireChanges(cmd, "description", "vm-provisioning"); err != nil {
			return v1.VlanUpdateResponse{}, err
		}
		var request v1.VlanUpdateRequest
		if cmd.Flags().Changed("description") {
			request.DescriptionCustomer = &description
		}
		if cmd.Flags().Changed("vm-provisioning") {
			request.VMProvisioning = &vmProvisioning
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return v1.VlanUpdateResponse{}, err
		}
		vlans := sdk.V1().Vlans()
		id, err := vlanPath(ctx, cmd, vlans, input)
		if err != nil {
			return v1.VlanUpdateResponse{}, err
		}
		return anx.UpdateVLAN(ctx, vlans, id, request)
	})
	cmd.Flags().StringVar(&description, "description", "", "customer description")
	cmd.Flags().BoolVar(&vmProvisioning, "vm-provisioning", false, "allow VM provisioning")
	cmd.Example = "  anexia vlan update VLAN1234 --description 'Public frontend network'"
	return cmd
}

func newVLANDelete(opts *globalOptions) *cobra.Command {
	return command.Delete(opts, "VLAN", false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		vlan, err := getVLAN(ctx, cmd, opts, input)
		return command.Identity{ID: vlan.Identifier, Name: vlan.Name}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		path, err := command.PathID("VLAN", id)
		if err != nil {
			return err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return err
		}
		return sdk.V1().Vlans().Delete(ctx, path)
	})
}

func vlanPath(ctx context.Context, cmd *cobra.Command, vlans v1.VlansAPI, input string) (string, error) {
	id, err := command.Resolve(ctx, "VLAN", input, func(ctx context.Context) ([]command.Identity, error) { return vlanIdentities(ctx, cmd, vlans) })
	if err != nil {
		return "", err
	}
	return command.PathID("VLAN", id)
}

// A wait failure follows a successful write, so drop the create error prefix.
type networkCreateWaitError struct {
	noun, id string
	cause    error
}

func (e *networkCreateWaitError) Error() string {
	return fmt.Sprintf("%s %s was created, but readiness was not confirmed: %v; check with 'anexia %s get %s' instead of creating again", e.noun, e.id, e.cause, e.noun, e.id)
}

func (e *networkCreateWaitError) Unwrap() error { return e.cause }

func reportNetworkCreateWaitError(cmd *cobra.Command, opts *globalOptions) *cobra.Command {
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		err := run(cmd, args)
		if waitErr, ok := errors.AsType[*networkCreateWaitError](err); ok {
			return opts.Fail(waitErr)
		}
		return err
	}
	return cmd
}

// networkCreateResult renders either the POST response or the final GET response.
type networkCreateResult struct {
	object                any
	name, id, description string
}

func (r networkCreateResult) MarshalJSON() ([]byte, error) { return json.Marshal(r.object) }

func networkCreateColumns() []resource.Column[networkCreateResult] {
	return vlanColumns(func(r *networkCreateResult) string { return r.name }, func(r *networkCreateResult) string { return r.id }, func(r *networkCreateResult) string { return r.description })
}

func vlanIdentities(ctx context.Context, cmd *cobra.Command, vlans v1.VlansAPI) ([]command.Identity, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), 0, command.SDKPage(vlans.ListPageFetcher(v1.VlanListParams{})))
	identities := make([]command.Identity, 0, len(items))
	for _, v := range items {
		identities = append(identities, command.Identity{ID: v.Identifier, Name: v.Name})
	}
	return identities, err
}

func vlanCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return vlanIdentities(ctx, cmd, sdk.V1().Vlans())
	})
}
