package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	frontier "go.anx.io/go-anxcloud/pkg/apis/frontier/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newFrontierDeployment(opts *globalOptions) *cobra.Command {
	r := frontierResource[frontier.Deployment, *frontier.Deployment]{opts: opts, noun: "deployment", plural: "deployments", object: func(id string) *frontier.Deployment { return &frontier.Deployment{Identifier: id} }, identity: func(d *frontier.Deployment) command.Identity {
		return command.Identity{ID: d.Identifier, Name: d.Name, Code: d.Slug}
	}}
	r.detail = []resource.Column[frontier.Deployment]{
		{Name: "slug", Value: func(d *frontier.Deployment) string { return d.Slug }},
		{Name: "state", Value: func(d *frontier.Deployment) string { return d.State }},
	}
	create := command.Create(opts, r.noun, r.columns(), func(ctx context.Context, cmd *cobra.Command) (frontier.Deployment, error) {
		var d frontier.Deployment
		input, err := cmd.Flags().GetString("api")
		if err != nil {
			return d, err
		}
		if err := frontierString(cmd, "slug", &d.Slug); err != nil {
			return d, err
		}
		a, err := frontierAPIs(opts).get(ctx, cmd, input, "")
		if err != nil {
			return d, err
		}
		id, err := command.PathID("API", a.Identifier)
		if err != nil {
			return d, err
		}
		// The SDK interpolates this value before parsing the deployment URL.
		d.APIIdentifier = id
		if a.DeploymentIdentifier != "" {
			if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Replace the live deployment of %q (%s)?", a.Name, a.Identifier), opts.AssumeYes()); err != nil {
				return d, err
			}
		}
		legacy, err := opts.API(cmd.Flags())
		if err != nil {
			return d, err
		}
		requestCtx, cancel := opts.Context(cmd.Context())
		defer cancel()
		if err := legacy.Create(requestCtx, &d); err != nil {
			return d, err
		}
		d.APIIdentifier = a.Identifier
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "started deployment of %q (%s)\n", a.Name, a.Identifier); err != nil {
			return d, err
		}
		return d, nil
	})
	create.Flags().String("api", "", "API name or identifier")
	create.Flags().String("slug", "", "deployment slug")
	command.Required(create, "api")
	registerCompletion(create, "api", frontierAPIs(opts).completion(false))
	create.Example = "  anexia api-gateway deployment create --api storefront --slug production"
	return r.group("Manage Frontier deployments", create)
}
