package cli

import (
	"context"
	"strings"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/lbaas"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func lbReadOnly[L, G any](opts *globalOptions, noun, plural string, identity func(*L) command.Identity, getColumns []resource.Column[G], client func(lbaas.API) (paging.PageFetcher[L], func(context.Context, string) (G, error))) *cobra.Command {
	list := func(ctx context.Context, cmd *cobra.Command, limit int) ([]L, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		fetch, _ := client(sdk.V1().LBaaS())
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.SDKPage(fetch))
	}
	identities := func(ctx context.Context, cmd *cobra.Command) ([]command.Identity, error) {
		items, err := list(ctx, cmd, 0)
		return lbIdentities(items, identity), err
	}
	get := func(ctx context.Context, cmd *cobra.Command, input string) (G, error) {
		var item G
		id, err := command.Resolve(ctx, noun, input, func(ctx context.Context) ([]command.Identity, error) {
			return identities(ctx, cmd)
		})
		if err != nil {
			return item, err
		}
		id, err = command.PathID(noun, id)
		if err != nil {
			return item, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return item, err
		}
		_, fetch := client(sdk.V1().LBaaS())
		return fetch(ctx, id)
	}
	reading := command.Get(opts, noun, getColumns, get)
	reading.ValidArgsFunction = firstCompletion(command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		return identities(ctx, cmd)
	}))
	return resource.Noun(noun, plural, "Read "+strings.ReplaceAll(plural, "-", " "),
		command.List(opts, plural, lbIdentityColumns(identity), list), reading)
}

func newLBMapCommand(opts *globalOptions) *cobra.Command {
	return lbReadOnly(opts, "map", "maps", func(o *lbaas.MapListItem) command.Identity {
		return command.Identity{ID: o.Identifier, Name: o.Name}
	}, []resource.Column[lbaas.MapGetResponse]{{Name: "identifier", Value: func(o *lbaas.MapGetResponse) string { return o.Identifier }}},
		func(a lbaas.API) (paging.PageFetcher[lbaas.MapListItem], func(context.Context, string) (lbaas.MapGetResponse, error)) {
			c := a.Maps()
			return c.ListPageFetcher(lbaas.MapListParams{}), c.Get
		})
}

func newLBCertificateCommand(opts *globalOptions) *cobra.Command {
	return lbReadOnly(opts, "certificate", "certificates", func(o *lbaas.SslListItem) command.Identity {
		return command.Identity{ID: o.Identifier, Name: o.Name}
	}, []resource.Column[lbaas.SslGetResponse]{{Name: "identifier", Value: func(o *lbaas.SslGetResponse) string { return o.Identifier }}},
		func(a lbaas.API) (paging.PageFetcher[lbaas.SslListItem], func(context.Context, string) (lbaas.SslGetResponse, error)) {
			c := a.Ssls()
			return c.ListPageFetcher(lbaas.SslListParams{}), c.Get
		})
}

func newLBSwitchingRuleCommand(opts *globalOptions) *cobra.Command {
	return lbReadOnly(opts, "backend-switching-rule", "backend-switching-rules", func(o *lbaas.BackendSwitchingRuleListItem) command.Identity {
		return command.Identity{ID: o.Identifier, Name: o.Name}
	}, lbIdentityColumns(func(o *lbaas.BackendSwitchingRuleGetResponse) command.Identity {
		return command.Identity{ID: o.Identifier, Name: o.Name}
	}),
		func(a lbaas.API) (paging.PageFetcher[lbaas.BackendSwitchingRuleListItem], func(context.Context, string) (lbaas.BackendSwitchingRuleGetResponse, error)) {
			c := a.BackendSwitchingRules()
			return c.ListPageFetcher(lbaas.BackendSwitchingRuleListParams{}), c.Get
		})
}
