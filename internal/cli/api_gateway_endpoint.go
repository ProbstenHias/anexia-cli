package cli

import (
	"context"

	"github.com/spf13/cobra"
	frontier "go.anx.io/go-anxcloud/pkg/apis/frontier/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
)

func frontierEndpoints(opts *globalOptions) frontierResource[frontier.Endpoint, *frontier.Endpoint] {
	return frontierResource[frontier.Endpoint, *frontier.Endpoint]{opts: opts, noun: "endpoint", plural: "endpoints", object: func(id string) *frontier.Endpoint { return &frontier.Endpoint{Identifier: id} }, identity: func(e *frontier.Endpoint) command.Identity {
		return command.Identity{ID: e.Identifier, Name: e.Name, Code: e.Path}
	}, scopeFlag: "api", scopeID: func(e *frontier.Endpoint) string { return e.APIIdentifier }, scopeResolve: func(ctx context.Context, cmd *cobra.Command, input string) (string, error) {
		return frontierAPIs(opts).resolve(ctx, cmd, input, "")
	}}
}

func newFrontierEndpoint(opts *globalOptions) *cobra.Command {
	r := frontierEndpoints(opts)
	create, update := r.writes(func(_ context.Context, cmd *cobra.Command, e *frontier.Endpoint, scope string) error {
		if cmd.Name() == "update" {
			if err := command.RequireChanges(cmd, "name", "path"); err != nil {
				return err
			}
		} else {
			e.APIIdentifier = scope
		}
		if err := frontierString(cmd, "name", &e.Name); err != nil {
			return err
		}
		if err := frontierString(cmd, "path", &e.Path); err != nil {
			return err
		}
		return nil
	})
	for _, cmd := range []*cobra.Command{create, update} {
		cmd.Flags().String("name", "", "endpoint name")
		cmd.Flags().String("path", "", "endpoint path")
	}
	command.Required(create, "name", "path")
	create.Example = "  anexia api-gateway endpoint create --api storefront --name health --path /health"
	update.Example = "  anexia api-gateway endpoint update health --api storefront --path /healthz"
	return r.group("Manage Frontier endpoints", create, update)
}
