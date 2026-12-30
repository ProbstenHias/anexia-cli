package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	sdkK8s "github.com/anexia/go-anxsdk/v2/kubernetes"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type k8sChildData map[string]any

func (d k8sChildData) text(key string) string { v, _ := d[key].(string); return v }

func (d k8sChildData) reference(key string) k8sChildData { v, _ := d[key].(map[string]any); return v }

type k8sChildObject struct {
	collection, id, pool string
	fields               map[string]any
	data                 k8sChildData
}

func (o *k8sChildObject) UnmarshalJSON(b []byte) error                  { return json.Unmarshal(b, &o.data) }
func (o *k8sChildObject) GetIdentifier(context.Context) (string, error) { return o.id, nil }
func (o *k8sChildObject) EndpointURL(context.Context) (*url.URL, error) {
	u := &url.URL{Path: "/api/kubernetes/v2/" + o.collection}
	if o.pool != "" {
		u.RawQuery = url.Values{"nodepool": []string{o.pool}}.Encode()
	}
	return u, nil
}
func (o *k8sChildObject) FilterAPIRequestBody(context.Context) (any, error) { return o.fields, nil }
func (*k8sChildObject) FilterAPIRequest(_ context.Context, r *http.Request) (*http.Request, error) {
	if r.Method == http.MethodPut {
		r.Method = http.MethodPatch
	}
	return r, nil
}

func newK8sNodePoolChild(opts *globalOptions, noun string) *cobra.Command {
	collection := "node_pool_" + noun
	columns := []resource.Column[k8sChildData]{
		{Name: "name", Value: func(d *k8sChildData) string { return d.text("name") }},
		{Name: "identifier", Value: func(d *k8sChildData) string { return d.text("identifier") }},
	}
	var pool string
	scope := func(ctx context.Context, cmd *cobra.Command) (api.API, string, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, "", err
		}
		id, err := k8sNodePoolID(ctx, cmd, a, pool)
		return a, id, err
	}
	read := func(ctx context.Context, cmd *cobra.Command, input string) (k8sChildData, error) {
		a, poolID, err := scope(ctx, cmd)
		if err != nil {
			return nil, err
		}
		id, err := command.Resolve(ctx, noun, input, func(ctx context.Context) ([]command.Identity, error) {
			objects, err := k8sListChildren(ctx, cmd, a, collection, poolID, 0)
			return k8sChildIdentities(objects), err
		})
		if err != nil {
			return nil, err
		}
		if _, err := command.PathID(noun, id); err != nil {
			return nil, err
		}
		obj := k8sChildObject{collection: collection, id: id}
		if err := a.Get(ctx, &obj); err != nil {
			return nil, err
		}
		actual := obj.data.text("nodepool")
		if actual == "" {
			actual = obj.data.reference("nodepool").text("identifier")
		}
		if !strings.EqualFold(actual, poolID) {
			return nil, fmt.Errorf("%s %q in node pool %q: %w", noun, input, pool, api.ErrNotFound)
		}
		return obj.data, nil
	}
	list := command.List(opts, noun+"s", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]k8sChildData, error) {
		a, poolID, err := scope(ctx, cmd)
		if err != nil {
			return nil, err
		}
		return k8sListChildren(ctx, cmd, a, collection, poolID, limit)
	})
	create := command.Create(opts, noun, columns, func(ctx context.Context, cmd *cobra.Command) (k8sChildData, error) {
		fields, err := k8sChildFields(ctx, cmd, opts, noun)
		if err != nil {
			return nil, err
		}
		a, poolID, err := scope(ctx, cmd)
		if err != nil {
			return nil, err
		}
		fields["nodepool"] = poolID
		obj := k8sChildObject{collection: collection, fields: fields}
		err = a.Create(ctx, &obj)
		return obj.data, err
	})
	update := command.Update(opts, noun, columns, func(ctx context.Context, cmd *cobra.Command, input string) (k8sChildData, error) {
		fields, err := k8sChildFields(ctx, cmd, opts, noun)
		if err != nil {
			return nil, err
		}
		if len(fields) == 0 {
			return nil, errmap.Usagef("nothing to update")
		}
		previous, err := read(ctx, cmd, input)
		if err != nil {
			return nil, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		obj := k8sChildObject{collection: collection, id: previous.text("identifier"), fields: fields}
		if _, err := command.PathID(noun, obj.id); err != nil {
			return nil, err
		}
		if err := a.Update(ctx, &obj); err != nil {
			return nil, err
		}
		if obj.data == nil {
			if err := a.Get(ctx, &obj); err != nil {
				return nil, fmt.Errorf("update was applied, but reading it back failed: %w", err)
			}
		}
		return obj.data, nil
	})
	remove := command.Delete(opts, noun, false, func(ctx context.Context, cmd *cobra.Command, input string) (command.Identity, error) {
		obj, err := read(ctx, cmd, input)
		return command.Identity{ID: obj.text("identifier"), Name: obj.text("name")}, err
	}, func(ctx context.Context, cmd *cobra.Command, id string) error {
		if _, err := command.PathID(noun, id); err != nil {
			return err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		return a.Destroy(ctx, &k8sChildObject{collection: collection, id: id})
	})
	for _, cmd := range []*cobra.Command{create, update} {
		cmd.Flags().String("name", "", noun+" name")
		if noun == "disk" {
			cmd.Flags().Uint64("size", 0, "disk size in GiB")
			cmd.Flags().String("performance-type", "", "disk performance type (STD1 through STD5 or ENT1 through ENT6)")
		} else {
			cmd.Flags().String("vlan", "", "VLAN name or identifier")
			cmd.Flags().String("bandwidth-limit", "", "100mbit, 1gbit, or 10gbit")
		}
	}
	group := resource.Noun(noun, noun+"s", "Manage node pool "+noun+"s", list, command.Get(opts, noun, columns, read), create, update, remove)
	for _, cmd := range group.Commands() {
		cmd.Flags().StringVar(&pool, "node-pool", "", "node pool name or identifier")
		command.Required(cmd, "node-pool")
		registerCompletion(cmd, "node-pool", kubernetesNodePoolCompletion(opts))
	}
	completeK8sSelectors(group, command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		if pool == "" {
			return nil, nil
		}
		a, id, err := scope(ctx, cmd)
		if err != nil {
			return nil, err
		}
		items, err := k8sListChildren(ctx, cmd, a, collection, id, 0)
		return k8sChildIdentities(items), err
	}))
	for _, cmd := range []*cobra.Command{create, update} {
		if noun == "disk" {
			registerCompletion(cmd, "performance-type", k8sDiskTierCompletion())
		} else {
			registerCompletion(cmd, "vlan", vlanCompletion(opts))
			registerCompletion(cmd, "bandwidth-limit", command.CompleteValues("100mbit", "1gbit", "10gbit"))
		}
	}
	if noun == "disk" {
		create.Example = "  anexia k8s node-pool disk create --node-pool workers --name data --size 40"
		update.Example = "  anexia k8s node-pool disk update data --node-pool workers --size 80"
		command.Required(create, "name", "size")
	} else {
		create.Example = "  anexia k8s node-pool network create --node-pool workers --name private --vlan 0123456789abcdef0123456789abcdef"
		update.Example = "  anexia k8s node-pool network update private --node-pool workers --bandwidth-limit 1gbit"
		command.Required(create, "name", "vlan")
	}
	return group
}

func k8sListChildren(ctx context.Context, cmd *cobra.Command, a api.API, collection, pool string, limit int) ([]k8sChildData, error) {
	items, err := command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[k8sChildObject](a, &k8sChildObject{collection: collection, pool: pool}))
	data := make([]k8sChildData, 0, len(items))
	for i := range items {
		data = append(data, items[i].data)
	}
	return data, err
}

func k8sChildFields(ctx context.Context, cmd *cobra.Command, opts *globalOptions, noun string) (map[string]any, error) {
	fields := map[string]any{}
	if cmd.Flags().Changed("name") {
		name, err := cmd.Flags().GetString("name")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(name) == "" {
			return nil, errmap.Usagef("--name must not be empty")
		}
		fields["name"] = name
	}
	if noun == "disk" {
		return k8sDiskFields(cmd, fields)
	}
	if cmd.Flags().Changed("bandwidth-limit") {
		bandwidth, err := cmd.Flags().GetString("bandwidth-limit")
		if err != nil {
			return nil, err
		}
		switch strings.ToLower(bandwidth) {
		case "100mbit":
			fields["bandwidth_limit"] = sdkK8s.NetworkBandwidthLimit100Mbit
		case "1gbit":
			fields["bandwidth_limit"] = sdkK8s.NetworkBandwidthLimit1Gbit
		case "10gbit":
			fields["bandwidth_limit"] = sdkK8s.NetworkBandwidthLimit10Gbit
		default:
			return nil, errmap.Usagef("--bandwidth-limit must be 100mbit, 1gbit, or 10gbit")
		}
	}
	if cmd.Flags().Changed("vlan") {
		input, err := cmd.Flags().GetString("vlan")
		if err != nil {
			return nil, err
		}
		sdk, err := opts.SDK(cmd.Flags())
		if err != nil {
			return nil, err
		}
		id, err := vlanPath(ctx, cmd, sdk.V1().Vlans(), input)
		if err != nil {
			return nil, err
		}
		fields["vlan"], err = url.PathUnescape(id)
		if err != nil {
			return nil, err
		}
	}
	return fields, nil
}

func k8sDiskFields(cmd *cobra.Command, fields map[string]any) (map[string]any, error) {
	if cmd.Flags().Changed("size") {
		size, err := cmd.Flags().GetUint64("size")
		if err != nil {
			return nil, err
		}
		if size == 0 || size > math.MaxUint64/gibibyte {
			return nil, errmap.Usagef("--size must be a positive size in GiB that fits in bytes")
		}
		fields["size_bytes"] = size * gibibyte
	}
	if cmd.Flags().Changed("performance-type") {
		performance, err := cmd.Flags().GetString("performance-type")
		if err != nil {
			return nil, err
		}
		performance, err = k8sDiskTier("performance-type", performance)
		if err != nil {
			return nil, err
		}
		fields["performance_type"] = performance
	}
	return fields, nil
}

func k8sDiskTier(flag, performance string) (string, error) {
	performance = strings.ToUpper(performance)
	if len(performance) != 4 {
		return "", errmap.Usagef("--%s must be STD1 through STD5 or ENT1 through ENT6", flag)
	}
	level, err := strconv.Atoi(performance[3:])
	family := performance[:3]
	if err != nil || level < 1 || (family != "STD" || level > 5) && (family != "ENT" || level > 6) {
		return "", errmap.Usagef("--%s must be STD1 through STD5 or ENT1 through ENT6", flag)
	}
	return performance, nil
}
