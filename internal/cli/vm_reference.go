package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"
	vspherev1 "go.anx.io/go-anxcloud/pkg/apis/vsphere/v1"
	cpuperformancetypes "go.anx.io/go-anxcloud/pkg/vsphere/provisioning/cpuperformancetypes"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/ips"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/nictype"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func vmLocationPath(ctx context.Context, cmd *cobra.Command, opts *globalOptions, location string) (string, error) {
	if strings.TrimSpace(location) == "" {
		return "", errmap.Usagef("--location must not be empty")
	}
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return "", err
	}
	id, err := command.VSphereLocation(ctx, cmd.ErrOrStderr(), sdk, location)
	if err != nil {
		return "", err
	}
	return command.PathID("location", id)
}

func listVMTemplates(ctx context.Context, cmd *cobra.Command, opts *globalOptions, location, templateType string, limit int) ([]vspherev1.Template, error) {
	if templateType != string(vspherev1.TypeTemplate) && templateType != string(vspherev1.TypeFromScratch) {
		return nil, errmap.Usagef("--type must be templates or from_scratch")
	}
	id, err := vmLocationPath(ctx, cmd, opts, location)
	if err != nil {
		return nil, err
	}
	return listVMTemplatesAt(ctx, cmd, opts, id, vspherev1.TemplateType(templateType), limit)
}

func listVMTemplatesAt(ctx context.Context, cmd *cobra.Command, opts *globalOptions, path string, kind vspherev1.TemplateType, limit int) ([]vspherev1.Template, error) {
	a, err := opts.API(cmd.Flags())
	if err != nil {
		return nil, err
	}
	filter := &vspherev1.Template{Location: corev1.Location{Identifier: path}, Type: kind}
	return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[vspherev1.Template](a, filter))
}

func newVMTemplate(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[vspherev1.Template]{
		{Name: "name", Value: func(t *vspherev1.Template) string { return t.Name }},
		{Name: "build", Value: func(t *vspherev1.Template) string { return t.Build }},
		{Name: "bit", Value: func(t *vspherev1.Template) string { return t.Bit }},
		{Name: "identifier", Value: func(t *vspherev1.Template) string { return t.Identifier }},
	}
	var listLocation, listType, getLocation, getType, build string
	list := command.List(opts, "templates", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]vspherev1.Template, error) {
		return listVMTemplates(ctx, cmd, opts, listLocation, listType, limit)
	})
	get := command.Get(opts, "template", columns, func(ctx context.Context, cmd *cobra.Command, input string) (vspherev1.Template, error) {
		if strings.TrimSpace(input) == "" || (cmd.Flags().Changed("build") && strings.TrimSpace(build) == "") {
			return vspherev1.Template{}, errmap.Usagef("template name or identifier and --build must not be empty")
		}
		items, err := listVMTemplates(ctx, cmd, opts, getLocation, getType, 0)
		if err != nil {
			return vspherev1.Template{}, err
		}
		return selectVMTemplate(input, build, items)
	})
	for _, entry := range []struct {
		cmd                    *cobra.Command
		location, templateType *string
	}{{list, &listLocation, &listType}, {get, &getLocation, &getType}} {
		entry.cmd.Flags().StringVar(entry.location, "location", "", "vSphere location code, name or ID")
		registerCompletion(entry.cmd, "location", provisioningLocationCompletion(opts))
		entry.cmd.Flags().StringVar(entry.templateType, "type", string(vspherev1.TypeTemplate), "templates or from_scratch")
		command.Required(entry.cmd, "location")
		registerCompletion(entry.cmd, "type", command.CompleteValues("templates", "from_scratch"))
	}
	get.Flags().StringVar(&build, "build", "", "template build (newest by default)")
	get.ValidArgsFunction = firstCompletion(vmTemplateCompletion(opts, false))
	registerCompletion(get, "build", vmTemplateCompletion(opts, true))
	return resource.Noun("template", "templates", "Browse VM templates", list, get)
}

func selectVMTemplate(input, build string, items []vspherev1.Template) (vspherev1.Template, error) {
	var matches []vspherev1.Template
	newest := -1
	latest := build == "" || strings.EqualFold(build, vspherev1.LatestTemplateBuild)
	for i := range items {
		item := &items[i]
		if strings.EqualFold(item.Identifier, input) && (latest || strings.EqualFold(item.Build, build)) {
			return *item, nil
		}
		if !strings.EqualFold(item.Name, input) {
			continue
		}
		if !latest {
			if strings.EqualFold(item.Build, build) {
				matches = append(matches, *item)
			}
			continue
		}
		number, err := item.BuildNumber()
		if err == nil && number > newest {
			newest = number
			matches = matches[:0]
		}
		if (err == nil && number == newest) || (err != nil && newest == -1) {
			matches = append(matches, *item)
		}
	}
	switch len(matches) {
	case 0:
		return vspherev1.Template{}, vspherev1.ErrTemplateNotFound
	case 1:
		return matches[0], nil
	default:
		var candidates []string
		for i := range matches {
			item := &matches[i]
			candidates = append(candidates, (command.Identity{ID: item.Identifier, Name: item.Name}).String())
		}
		return vspherev1.Template{}, errmap.Usagef("template %q matches %s; use an identifier", input, strings.Join(candidates, ", "))
	}
}

func newVMCPUType(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[cpuperformancetypes.CPUPerformanceType]{
		{Name: "type", Value: func(t *cpuperformancetypes.CPUPerformanceType) string { return t.ID }},
		{Name: "prioritization", Value: func(t *cpuperformancetypes.CPUPerformanceType) string { return t.Prioritization }},
		{Name: "limit", Value: func(t *cpuperformancetypes.CPUPerformanceType) string { return fmt.Sprintf("%g %s", t.Limit, t.Unit) }},
	}
	list := command.List(opts, "CPU types", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]cpuperformancetypes.CPUPerformanceType, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := cpuperformancetypes.NewAPI(c).List(ctx)
		return limitVMReferences(items, limit), err
	})
	return resource.Noun("cpu-type", "cpu-types", "Browse VM CPU types", list)
}

func newVMNICType(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[string]{{Name: "type", Value: func(t *string) string { return *t }}}
	list := command.List(opts, "NIC types", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]string, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := nictype.NewAPI(c).List(ctx)
		return limitVMReferences(items, limit), err
	})
	return resource.Noun("nic-type", "nic-types", "Browse VM NIC types", list)
}

func newVMFreeIP(opts *globalOptions) *cobra.Command {
	var location, vlan string
	columns := []resource.Column[ips.IP]{
		{Name: "address", Value: func(ip *ips.IP) string { return ip.Text }},
		{Name: "prefix", Value: func(ip *ips.IP) string { return ip.Prefix }},
		{Name: "identifier", Value: func(ip *ips.IP) string { return ip.Identifier }},
	}
	list := command.List(opts, "free IPs", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]ips.IP, error) {
		items, err := listVMFreeIPs(ctx, cmd, opts, location, vlan)
		return limitVMReferences(items, limit), err
	})
	list.Flags().StringVar(&location, "location", "", "vSphere location code, name or ID")
	registerCompletion(list, "location", provisioningLocationCompletion(opts))
	list.Flags().StringVar(&vlan, "vlan", "", "VLAN name or ID")
	registerCompletion(list, "vlan", vlanCompletion(opts))
	command.Required(list, "location", "vlan")
	return resource.Noun("free-ip", "free-ips", "Browse available VM IP addresses", list)
}

func limitVMReferences[T any](items []T, limit int) []T {
	if limit > 0 && len(items) > limit {
		return items[:limit]
	}
	return items
}

func vmTemplateCompletion(opts *globalOptions, builds bool) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, prefix string) ([]command.Identity, error) {
		location, err := cmd.Flags().GetString("location")
		if err != nil || location == "" {
			return nil, err
		}
		kind := string(vspherev1.TypeTemplate)
		if cmd.Flags().Lookup("type") != nil {
			kind, err = cmd.Flags().GetString("type")
			if err != nil {
				return nil, err
			}
		}
		selector := ""
		if builds {
			if len(args) > 0 {
				selector = args[0]
			}
			if cmd.Flags().Lookup("template") != nil {
				selector, err = cmd.Flags().GetString("template")
				if err != nil {
					return nil, err
				}
			}
			if selector == "" {
				return nil, nil
			}
		}
		items, err := listVMTemplates(ctx, cmd, opts, location, kind, 0)
		if err != nil {
			return nil, err
		}
		ids := make([]command.Identity, 0, len(items))
		if !builds {
			build, err := cmd.Flags().GetString("build")
			if err != nil {
				return nil, err
			}
			return vmTemplateIdentities(items, build, prefix), nil
		}
		for _, item := range items {
			if strings.EqualFold(selector, item.Name) || strings.EqualFold(selector, item.Identifier) {
				ids = append(ids, command.Identity{ID: item.Build, Name: item.Build})
			}
		}
		return ids, nil
	})
}

func vmTemplateIdentities(items []vspherev1.Template, build, prefix string) []command.Identity {
	ids := make([]command.Identity, 0, len(items))
	seen := make(map[string]bool)
	for _, item := range items {
		if build != "" && !strings.EqualFold(build, vspherev1.LatestTemplateBuild) && !strings.EqualFold(build, item.Build) {
			continue
		}
		key := strings.ToLower(item.Name)
		if strings.HasPrefix(key, strings.ToLower(prefix)) && !seen[key] {
			selected, err := selectVMTemplate(item.Name, build, items)
			if err == nil {
				ids = append(ids, command.Identity{ID: selected.Identifier, Name: selected.Name})
				seen[key] = true
				continue
			}
		}
		if !seen[key] {
			ids = append(ids, command.Identity{ID: item.Identifier, Name: item.Name, CompleteID: true})
		}
	}
	return ids
}

func vmCPUCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		types, err := cpuperformancetypes.NewAPI(c).List(ctx)
		ids := make([]command.Identity, 0, len(types))
		for _, kind := range types {
			ids = append(ids, command.Identity{ID: kind.ID})
		}
		return ids, err
	})
}

func vmNICCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		types, err := nictype.NewAPI(c).List(ctx)
		ids := make([]command.Identity, 0, len(types))
		for _, kind := range types {
			ids = append(ids, command.Identity{ID: kind})
		}
		return ids, err
	})
}

func listVMFreeIPs(ctx context.Context, cmd *cobra.Command, opts *globalOptions, location, vlan string) ([]ips.IP, error) {
	if strings.TrimSpace(vlan) == "" {
		return nil, errmap.Usagef("--vlan must not be empty")
	}
	loc, err := vmLocationPath(ctx, cmd, opts, location)
	if err != nil {
		return nil, err
	}
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return nil, err
	}
	vid, err := vlanPath(ctx, cmd, sdk.V1().Vlans(), vlan)
	if err != nil {
		return nil, err
	}
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return nil, err
	}
	items, err := ips.NewAPI(c).GetFree(ctx, loc, vid)
	return items, err
}

func vmFreeIPCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		location, err := cmd.Flags().GetString("location")
		if err != nil || location == "" {
			return nil, err
		}
		vlan, err := cmd.Flags().GetString("vlan")
		if err != nil || vlan == "" {
			return nil, err
		}
		items, err := listVMFreeIPs(ctx, cmd, opts, location, vlan)
		ids := make([]command.Identity, 0, len(items))
		for _, item := range items {
			ids = append(ids, command.Identity{ID: item.Identifier, Name: item.Text})
		}
		return ids, err
	})
}
