package cli

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	clouddns "go.anx.io/go-anxcloud/pkg/apis/clouddns/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/output"
)

func registerCompletions(root *cobra.Command, opts *globalOptions) {
	vm := command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string) ([]command.Identity, error) {
		return vmIdentities(ctx, cmd, opts, "")
	})
	vlan := command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return vlanIdentities(ctx, cmd, sdk.V1().Vlans())
	})
	location := command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string) ([]command.Identity, error) {
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := listLocations(ctx, cmd, sdk, 0)
		return locationIdentities(items), err
	})
	zones := command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string) ([]command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := listDNSZones(ctx, cmd, a, 0)
		matches := make([]command.Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, command.Identity{ID: item.Name, Name: item.Name})
		}
		return matches, err
	})
	recordTypes := command.CompleteValues("A", "AAAA", "CAA", "CNAME", "MX", "NS", "PTR", "SOA", "SRV", "TXT")
	records := command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string) ([]command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := listRecords(ctx, a, &clouddns.Record{ZoneName: args[0]})
		matches := make([]command.Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, command.Identity{ID: item.Identifier, Name: recordName(item.Name), CompleteID: true})
		}
		return matches, err
	})
	walkCompletionTree(root, func(cmd *cobra.Command) {
		path := cmd.CommandPath()
		parent := strings.TrimSuffix(path, " "+cmd.Name())
		switch parent {
		case "anexia vm":
			switch cmd.Name() {
			case "get", "update", "delete", "start", "stop", "restart":
				cmd.ValidArgsFunction = firstCompletion(vm)
			}
		case "anexia vlan":
			switch cmd.Name() {
			case "get", "update", "delete":
				cmd.ValidArgsFunction = firstCompletion(vlan)
			}
		case "anexia location":
			if cmd.Name() == "get" {
				cmd.ValidArgsFunction = firstCompletion(location)
			}
		case "anexia dns zone":
			switch cmd.Name() {
			case "get", "update", "delete", "apply":
				cmd.ValidArgsFunction = firstCompletion(zones)
			}
		case "anexia dns record":
			cmd.ValidArgsFunction = func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
				switch len(args) {
				case 0:
					return zones(cmd, args, prefix)
				case 1:
					if cmd.Name() == "get" || cmd.Name() == "update" || cmd.Name() == "delete" {
						return records(cmd, args, prefix)
					}
				case 2:
					if cmd.Name() != "list" {
						return recordTypes(cmd, args, prefix)
					}
				}
				return cobra.NoFileCompletions(cmd, args, prefix)
			}
		}
		registerFlagCompletions(cmd, func(flag string) cobra.CompletionFunc {
			switch flag {
			case "output":
				values := make([]string, 0, len(output.Formats))
				for _, format := range output.Formats {
					values = append(values, string(format))
				}
				return command.CompleteValues(values...)
			case "dnssec-mode":
				return command.CompleteValues("managed", "unvalidated")
			case "ip-version":
				return command.CompleteValues("4", "6")
			case "vlan":
				return vlan
			case "type":
				if parent == "anexia dns record" {
					return recordTypes
				}
				if parent == "anexia vm template" {
					return command.CompleteValues("templates", "from_scratch")
				}
			}
			return nil
		})
	})
}

func firstCompletion(complete cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return complete(cmd, args, prefix)
		}
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
}

func walkCompletionTree(cmd *cobra.Command, visit func(*cobra.Command)) {
	visit(cmd)
	for _, child := range cmd.Commands() {
		walkCompletionTree(child, visit)
	}
}

func registerFlagCompletions(cmd *cobra.Command, lookup func(string) cobra.CompletionFunc) {
	cmd.InitDefaultHelpFlag()
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if _, exists := cmd.GetFlagCompletionFunc(f.Name); exists {
			return
		}
		complete := lookup(f.Name)
		if complete == nil {
			switch {
			case f.Name == "file", f.Name == "config", f.Name == "ssh-key", f.Name == "script", strings.HasSuffix(f.Name, "-file"):
				complete = func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
					return nil, cobra.ShellCompDirectiveDefault
				}
			default:
				complete = cobra.NoFileCompletions
			}
		}
		if err := cmd.RegisterFlagCompletionFunc(f.Name, complete); err != nil {
			panic(err)
		}
	})
}
