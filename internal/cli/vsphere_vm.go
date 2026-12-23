package cli

import (
	"context"
	"net/url"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"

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
		// The Engine matches whole names. An empty term with wildcards matches every VM.
		return &url.URL{
			Path:     "/api/vsphere/v1/search/by_name.json",
			RawQuery: url.Values{"name": {"%" + v.Name + "%"}}.Encode(),
		}, nil
	case types.OperationDestroy:
		return &url.URL{
			Path:     "/api/vsphere/v1/provisioning/vm.json",
			RawQuery: "delayed=false",
		}, nil
	default:
		return nil, api.ErrOperationNotSupported
	}
}

func newVSphereVMCommand(opts *globalOptions) *cobra.Command {
	return resource.Command(opts, resource.Spec[virtualMachine, *virtualMachine]{
		Noun:        "vm",
		Short:       "Work with vSphere virtual machines",
		List:        true,
		Delete:      true,
		AsyncDelete: true,
		Identify:    func(v *virtualMachine, id string) { v.Identifier = id },
		Filters: func(flags *pflag.FlagSet) func(*virtualMachine) {
			name := flags.String("name", "", "only list vms whose name contains this text, in any case")
			return func(v *virtualMachine) { v.Name = *name }
		},
		Columns: []resource.Column[virtualMachine]{
			{Name: "identifier", Value: func(v *virtualMachine) string { return v.Identifier }},
			{Name: "name", Value: func(v *virtualMachine) string { return v.Name }},
			{Name: "location", Value: func(v *virtualMachine) string { return v.LocationCode }},
			{Name: "ipv4", Value: func(v *virtualMachine) string { return v.PrimaryIPv4 }},
			{Name: "tags", Value: func(v *virtualMachine) string { return v.Tags }},
		},
	})
}
