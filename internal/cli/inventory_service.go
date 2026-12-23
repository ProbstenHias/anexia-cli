package cli

import (
	"context"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/core/service"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newInventoryServiceCommand(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[service.Service]{
		{Name: "name", Value: func(s *service.Service) string { return s.Name }},
		{Name: "title", Value: func(s *service.Service) string { return s.Title }},
		{Name: "category", Value: func(s *service.Service) string { return s.Category }},
		{Name: "identifier", Value: func(s *service.Service) string { return s.ID }},
	}
	list := command.List(opts, "services", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]service.Service, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, service.NewAPI(c).List)
	})
	return resource.Noun("service", "services", "Work with Anexia services", list)
}
