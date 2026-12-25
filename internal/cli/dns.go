package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	clouddnsv1 "go.anx.io/go-anxcloud/pkg/apis/clouddns/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

// newDNSCommand builds the "dns" group, covering the Engine's CloudDNS area:
// the zones you own and the records inside them.
func newDNSCommand(opts *globalOptions) *cobra.Command {
	return resource.Group("dns", "CloudDNS zones and records",
		newDNSZoneCommand(opts),
		newDNSRecordCommand(opts),
	)
}

// SOA defaults the CLI sends when a zone is created without them. The Engine
// requires all four, so leaving them at Go's zero value would produce a zone
// that refreshes and expires immediately rather than one the caller can fix
// later.
const (
	defaultRefresh = 3600
	defaultRetry   = 900
	defaultExpire  = 604800
	defaultTTL     = 3600
)

// newDNSZoneCommand builds "dns zone". The generic client covers the whole
// lifecycle, so only the two operations with no CRUD spelling, import and
// apply, are written by hand.
func newDNSZoneCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Group("zone", "Work with CloudDNS zones")
	cmd.Aliases = []string{"zones"}
	columns := []resource.Column[clouddnsv1.Zone]{
		{Name: "name", Value: func(z *clouddnsv1.Zone) string { return z.Name }},
		{Name: "master", Value: func(z *clouddnsv1.Zone) string { return strconv.FormatBool(z.IsMaster) }},
		{Name: "dnssec-mode", Value: func(z *clouddnsv1.Zone) string { return z.DNSSecMode }},
		{Name: "admin-email", Value: func(z *clouddnsv1.Zone) string { return z.AdminEmail }},
		{Name: "ttl", Value: func(z *clouddnsv1.Zone) string { return strconv.Itoa(z.TTL) }},
	}
	details := append(append([]resource.Column[clouddnsv1.Zone]{}, columns...),
		resource.Column[clouddnsv1.Zone]{Name: "name-servers", Value: zoneNameServers},
		resource.Column[clouddnsv1.Zone]{Name: "serial", Value: func(z *clouddnsv1.Zone) string {
			if rev := currentZoneRevision(z); rev != nil {
				return strconv.Itoa(rev.Serial)
			}
			return ""
		}},
		resource.Column[clouddnsv1.Zone]{Name: "state", Value: func(z *clouddnsv1.Zone) string {
			if rev := currentZoneRevision(z); rev != nil {
				return rev.State
			}
			return ""
		}},
	)
	var createPayload, updatePayload func(*clouddnsv1.Zone) error
	create := command.Create(opts, "zone", columns, func(ctx context.Context, cmd *cobra.Command) (clouddnsv1.Zone, error) {
		var z clouddnsv1.Zone
		if err := createPayload(&z); err != nil {
			return z, err
		}
		a, err := zoneAPI(opts, cmd, z.Name)
		if err != nil {
			return z, err
		}
		err = a.Create(ctx, &z)
		return z, err
	})
	createPayload = zoneCreateFlags(create.Flags())
	command.Required(create, "name", "admin-email")
	get := func(ctx context.Context, cmd *cobra.Command, name string) (clouddnsv1.Zone, error) {
		z := clouddnsv1.Zone{Name: name}
		a, err := zoneAPI(opts, cmd, name)
		if err != nil {
			return z, err
		}
		err = a.Get(ctx, &z)
		return z, err
	}
	update := command.Update(opts, "zone", columns, func(ctx context.Context, cmd *cobra.Command, name string) (clouddnsv1.Zone, error) {
		if err := updatePayload(&clouddnsv1.Zone{}); err != nil {
			return clouddnsv1.Zone{}, err
		}
		var z clouddnsv1.Zone
		a, err := zoneAPI(opts, cmd, name)
		if err != nil {
			return z, err
		}
		z.Name = name
		if err := a.Get(ctx, &z); err != nil {
			return z, err
		}
		if err := updatePayload(&z); err != nil {
			return z, err
		}
		z.Name = name
		err = a.Update(ctx, &z)
		return z, err
	})
	updatePayload = zoneUpdateFlags(update.Flags())
	list := command.List(opts, "zones", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]clouddnsv1.Zone, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return listDNSZones(ctx, cmd, a, limit)
	})
	remove := command.Delete(opts, "zone", false, func(_ context.Context, _ *cobra.Command, name string) (command.Identity, error) {
		return command.Identity{Name: name, ID: name}, resource.ValidateIdentifier("zone", name)
	}, func(ctx context.Context, cmd *cobra.Command, name string) error {
		a, err := zoneAPI(opts, cmd, name)
		if err != nil {
			return err
		}
		return a.Destroy(ctx, &clouddnsv1.Zone{Name: name})
	})

	importZone := newDNSZoneImportCommand(opts)
	read, apply := command.Get(opts, "zone", details, get), newDNSZoneApplyCommand(opts)
	for _, entry := range []*cobra.Command{read, update, remove, apply, importZone} {
		entry.ValidArgsFunction = firstCompletion(zonesCompletion(opts))
	}
	for _, entry := range []*cobra.Command{create, update} {
		registerCompletion(entry, "dnssec-mode", command.CompleteValues("managed", "unvalidated"))
	}
	cmd.AddCommand(list, read, create, update, remove, importZone, apply)

	create.Example = "  anexia dns zone create --name example.com --admin-email dns@example.com"
	update.Example = "  anexia dns zone update example.com --ttl 300"
	return cmd
}

func zoneAPI(opts *globalOptions, cmd *cobra.Command, name string) (api.API, error) {
	if err := resource.ValidateIdentifier("zone", name); err != nil {
		return nil, err
	}
	return opts.API(cmd.Flags())
}

func zoneNameServers(z *clouddnsv1.Zone) string {
	names := make([]string, 0, len(z.DNSServers))
	for _, server := range z.DNSServers {
		name := server.Alias
		if name == "" {
			name = server.Server
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func currentZoneRevision(z *clouddnsv1.Zone) *clouddnsv1.Revision {
	for i := range z.Revisions {
		if z.CurrentRevision != "" && z.Revisions[i].Identifier == z.CurrentRevision {
			return &z.Revisions[i]
		}
	}
	return nil
}

// zoneFields registers the flags shared by zone create and update, returning
// the values so each verb can decide which are required.
type zoneFields struct {
	name             *string
	adminEmail       *string
	master           *bool
	dnssecMode       *string
	refresh          *int
	retry            *int
	expire           *int
	ttl              *int
	masterNS         *string
	notifyAllowedIPs *[]string
}

// registerZoneFields declares every zone payload flag except --name, which
// only create takes. Update addresses the zone by its positional name and the
// Engine's update endpoint carries the name only in the body, so a --name there
// would send a different zone_name with no old name anywhere in the request.
// Whether that renames or writes a different zone is not something go-anxcloud
// says, so the CLI does not offer renaming at all.
func registerZoneFields(flags *pflag.FlagSet) zoneFields {
	return zoneFields{
		adminEmail:       flags.String("admin-email", "", "admin email address used in the SOA record"),
		master:           flags.Bool("master", true, "run the zone as master rather than slave"),
		dnssecMode:       flags.String("dnssec-mode", "unvalidated", `DNSSEC mode: "managed" or "unvalidated"`),
		refresh:          flags.Int("refresh", defaultRefresh, "refresh value used in the SOA record"),
		retry:            flags.Int("retry", defaultRetry, "retry value used in the SOA record"),
		expire:           flags.Int("expire", defaultExpire, "expire value used in the SOA record"),
		ttl:              flags.Int("ttl", defaultTTL, "default time to live for NS records"),
		masterNS:         flags.String("master-ns", "", "master name server"),
		notifyAllowedIPs: flags.StringArray("notify-allowed-ip", nil, "IP address allowed to initiate a domain transfer, repeatable"),
	}
}

func zoneCreateFlags(flags *pflag.FlagSet) func(*clouddnsv1.Zone) error {
	fields := registerZoneFields(flags)
	fields.name = flags.String("name", "", "zone name")

	return func(z *clouddnsv1.Zone) error {
		if *fields.name == "" {
			return errmap.Usagef("--name is required")
		}

		if *fields.adminEmail == "" {
			return errmap.Usagef("--admin-email is required")
		}

		z.Name = *fields.name
		z.AdminEmail = *fields.adminEmail
		z.IsMaster = *fields.master
		z.DNSSecMode = *fields.dnssecMode
		z.Refresh = *fields.refresh
		z.Retry = *fields.retry
		z.Expire = *fields.expire
		z.TTL = *fields.ttl
		z.MasterNS = *fields.masterNS
		z.NotifyAllowedIPs = *fields.notifyAllowedIPs

		return nil
	}
}

// zoneUpdateFlags applies only the flags the user actually set, so an update
// names what is changing rather than restating the whole zone. Every field
// keeps the value the preceding read returned unless a flag was passed.
func zoneUpdateFlags(flags *pflag.FlagSet) func(*clouddnsv1.Zone) error {
	fields := registerZoneFields(flags)
	// Unset flags keep the zone's values, so help must not show the create defaults.
	for name, zero := range map[string]string{"master": "false", "dnssec-mode": "", "refresh": "0", "retry": "0", "expire": "0", "ttl": "0"} {
		flags.Lookup(name).DefValue = zero
	}

	return func(z *clouddnsv1.Zone) error {
		changed := 0

		for name, apply := range map[string]func(){
			"admin-email":       func() { z.AdminEmail = *fields.adminEmail },
			"master":            func() { z.IsMaster = *fields.master },
			"dnssec-mode":       func() { z.DNSSecMode = *fields.dnssecMode },
			"refresh":           func() { z.Refresh = *fields.refresh },
			"retry":             func() { z.Retry = *fields.retry },
			"expire":            func() { z.Expire = *fields.expire },
			"ttl":               func() { z.TTL = *fields.ttl },
			"master-ns":         func() { z.MasterNS = *fields.masterNS },
			"notify-allowed-ip": func() { z.NotifyAllowedIPs = *fields.notifyAllowedIPs },
		} {
			if flags.Changed(name) {
				apply()

				changed++
			}
		}

		if changed == 0 {
			return errmap.Usagef("nothing to update: pass at least one field to change")
		}

		return nil
	}
}

func listDNSZones(ctx context.Context, cmd *cobra.Command, a api.API, limit int) ([]clouddnsv1.Zone, error) {
	return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[clouddnsv1.Zone](a, &clouddnsv1.Zone{}))
}

func zonesCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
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
}
