package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"
	clouddnsv1 "go.anx.io/go-anxcloud/pkg/apis/clouddns/v1"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newDNSRecordCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Command(opts, resource.Spec[clouddnsv1.Record, *clouddnsv1.Record]{
		Noun: "record", Short: "Work with CloudDNS records", Delete: true,
		Identify: func(r *clouddnsv1.Record, id string) { r.Identifier = id },
		Scope:    recordZoneFlag, CreatePayload: recordCreateFlags, Columns: recordColumns(),
	})
	cmd.AddCommand(newDNSRecordListCommand(opts), newDNSRecordGetCommand(opts), newDNSRecordUpdateCommand(opts))
	return cmd
}

func recordColumns() []resource.Column[clouddnsv1.Record] {
	return []resource.Column[clouddnsv1.Record]{
		{Name: "identifier", Value: func(r *clouddnsv1.Record) string { return r.Identifier }},
		{Name: "name", Value: func(r *clouddnsv1.Record) string { return r.Name }},
		{Name: "type", Value: func(r *clouddnsv1.Record) string { return r.Type }},
		{Name: "rdata", Value: func(r *clouddnsv1.Record) string { return r.RData }},
		{Name: "ttl", Value: func(r *clouddnsv1.Record) string { return strconv.Itoa(r.TTL) }},
	}
}

func newDNSRecordListCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{Use: "list <zone>", Short: "List records", ValidArgsFunction: cobra.NoFileCompletions,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errmap.Usagef("specify one zone name")
			}
			return nil
		},
	}
	filter := clouddnsv1.Record{}
	flags := cmd.Flags()
	flags.StringVar(&filter.Name, "name", "", "only list records with this name")
	flags.StringVar(&filter.Type, "type", "", "only list records of this type")
	flags.StringVar(&filter.RData, "rdata", "", "only list records with this record data")
	limit := flags.Int("limit", 0, "maximum results (0 means all)")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *limit < 0 {
			return errmap.Usagef("--limit must not be negative")
		}
		for name, value := range map[string]string{"name": filter.Name, "type": filter.Type, "rdata": filter.RData} {
			if flags.Changed(name) && strings.TrimSpace(value) == "" {
				return errmap.Usagef("--%s cannot be empty", name)
			}
		}
		if err := resource.ValidateIdentifier("zone", args[0]); err != nil {
			return err
		}
		w, err := opts.Writer(cmd.OutOrStdout())
		if err != nil {
			return err
		}
		a, err := opts.API(flags)
		if err != nil {
			return err
		}
		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()
		query := filter
		query.ZoneName = args[0]
		records, err := listRecords(ctx, a, &query)
		if err != nil {
			return opts.Fail(fmt.Errorf("listing records in %q: %w", args[0], err))
		}
		if *limit > 0 && *limit < len(records) {
			records = records[:*limit]
		}
		headers, _ := recordTable(&clouddnsv1.Record{})
		return resource.RenderList(cmd, w, "records", records, headers, func(r *clouddnsv1.Record) []string {
			_, row := recordTable(r)
			return row
		})
	}
	return cmd
}

func recordZoneFlag(flags *pflag.FlagSet) func(*clouddnsv1.Record) error {
	zone := flags.String("zone", "", "name of the zone the record belongs to")
	return func(r *clouddnsv1.Record) error {
		scope, err := recordZone(*zone)
		r.ZoneName = scope
		return err
	}
}

func recordZone(zone string) (string, error) {
	if zone == "" {
		return "", errmap.Usagef("--zone is required")
	}
	return zone, resource.ValidateIdentifier("zone", zone)
}

func newDNSRecordGetCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use: "get <zone> <record-id> | <zone> <name> <type>", Short: "Get a record",
		Args: recordSelectorArgs, ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := opts.Writer(cmd.OutOrStdout())
			if err != nil {
				return err
			}
			a, err := opts.API(cmd.Flags())
			if err != nil {
				return err
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			r, err := findRecord(ctx, a, args[0], args[1:]...)
			if err != nil {
				return opts.Fail(fmt.Errorf("reading record in %q: %w", args[0], err))
			}
			return renderRecord(w, r)
		},
	}
}

func recordSelectorArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.RangeArgs(2, 3)(cmd, args); err != nil {
		return errmap.Usage(err)
	}
	if err := resource.ValidateIdentifier("zone", args[0]); err != nil {
		return err
	}
	if len(args) == 2 {
		return resource.ValidateIdentifier("record", args[1])
	}
	if strings.TrimSpace(args[2]) == "" {
		return errmap.Usagef("record type cannot be empty")
	}
	return nil
}

func recordName(name string) string {
	if name == "" {
		return "@"
	}
	return name
}

// recordFields registers the flags shared by record create and update.
type recordFields struct {
	name       *string
	recordType *string
	rdata      *string
	region     *string
	ttl        *int
	comment    *string
}

func registerRecordFields(flags *pflag.FlagSet) recordFields {
	return recordFields{
		name:       flags.String("name", "", `record name, "@" for the domain root`),
		recordType: flags.String("type", "", "record type, such as A or CNAME"),
		rdata:      flags.String("rdata", "", "record data"),
		region:     flags.String("region", "", "region the record applies to"),
		// Defaulted rather than left at zero because of how a create is
		// read back: go-anxcloud finds the new record in the returned zone
		// by matching name, type, rdata and TTL. Sending no TTL lets the
		// Engine fill in the zone's default, which then does not match what
		// was sent, and a create that worked is reported as a record that
		// cannot be found. Naming the value keeps both ends agreeing.
		ttl:     flags.Int("ttl", defaultTTL, "time to live in seconds"),
		comment: flags.String("comment", "", "comment stored with the record"),
	}
}

func recordCreateFlags(flags *pflag.FlagSet) func(*clouddnsv1.Record) error {
	fields := registerRecordFields(flags)

	return func(r *clouddnsv1.Record) error {
		// go-anxcloud refuses an empty name outright, because the Engine
		// spells the domain root "@" rather than leaving the name blank.
		// Saying so here beats a library error the user cannot act on.
		if *fields.name == "" {
			return errmap.Usagef(`--name is required, use "@" for the domain root`)
		}

		if *fields.recordType == "" {
			return errmap.Usagef("--type is required")
		}

		if *fields.rdata == "" {
			return errmap.Usagef("--rdata is required")
		}

		if err := checkTTL(*fields.ttl); err != nil {
			return err
		}

		r.Name = *fields.name
		r.Type = *fields.recordType
		r.RData = unquoteTXT(*fields.recordType, *fields.rdata)
		r.Region = *fields.region
		r.TTL = *fields.ttl

		if flags.Changed("comment") {
			r.Comment = fields.comment
		}

		return nil
	}
}

// newDNSRecordUpdateCommand builds "dns record update <id>".
//
// This is the one record verb the registry cannot build, because an update
// there is a Get followed by an Update and go-anxcloud answers a record Get
// with api.ErrOperationNotSupported. Listing the zone and picking the record
// out is the only read available, and without a read the user would have to
// restate every field on every change.
func newDNSRecordUpdateCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update a record",
		Args:  cobra.ExactArgs(1),
	}

	flags := cmd.Flags()
	zone := flags.String("zone", "", "name of the zone the record belongs to")
	fields := registerRecordFields(flags)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := resource.ValidateIdentifier("record", args[0]); err != nil {
			return err
		}

		scope, err := recordZone(*zone)
		if err != nil {
			return err
		}

		w, err := opts.Writer(cmd.OutOrStdout())
		if err != nil {
			return err
		}

		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}

		ctx, cancel := opts.Context(cmd.Context())
		defer cancel()

		found, err := findRecord(ctx, a, scope, args[0])
		if err != nil {
			return opts.Fail(fmt.Errorf("reading record %q: %w", args[0], err))
		}

		if err := applyRecordChanges(flags, fields, found); err != nil {
			return err
		}

		if err := a.Update(ctx, found); err != nil {
			return opts.Fail(fmt.Errorf("updating record %q: %w", args[0], err))
		}

		return renderRecord(w, found)
	}

	return cmd
}

// findRecord reads one record out of its zone's listing, which is the only way
// to read a single record: the Engine has no endpoint for one.
//
// The listing is unpaginated, so a single request returns the whole zone.
func listRecords(ctx context.Context, a api.API, filter *clouddnsv1.Record) ([]clouddnsv1.Record, error) {
	var info types.PageInfo
	if err := a.List(ctx, filter, api.Paged(1, resource.MaxLimit, &info)); err != nil {
		return nil, err
	}

	var records []clouddnsv1.Record

	info.Next(&records)

	return records, info.Error()
}

func findRecord(ctx context.Context, a api.API, scope string, selector ...string) (*clouddnsv1.Record, error) {
	records, err := listRecords(ctx, a, &clouddnsv1.Record{ZoneName: scope})
	if err != nil {
		return nil, err
	}
	var ids []string
	var found *clouddnsv1.Record
	for i := range records {
		r := &records[i]
		if len(selector) == 1 && strings.EqualFold(r.Identifier, selector[0]) ||
			len(selector) == 2 && strings.EqualFold(recordName(r.Name), recordName(selector[0])) && strings.EqualFold(r.Type, selector[1]) {
			ids = append(ids, r.Identifier)
			found = r
		}
	}
	if len(ids) > 1 {
		return nil, errmap.Usagef("multiple records match in zone %q; use a record ID: %s", scope, strings.Join(ids, ", "))
	}
	if found == nil {
		return nil, fmt.Errorf("%w: no matching record in zone %q", api.ErrNotFound, scope)
	}
	return found, nil
}

// checkTTL refuses a TTL of zero on a record write.
//
// The Engine reads zero as "use the zone's default" and substitutes it, but
// go-anxcloud finds the written record in the response by matching the TTL it
// sent. The substituted value never matches, so a write that succeeded is
// reported as a record that cannot be found, leaving the user thinking nothing
// happened when something did. Refusing up front is the only way to keep the
// report honest.
func checkTTL(ttl int) error {
	if ttl <= 0 {
		return errmap.Usagef("--ttl must be greater than zero: the Engine replaces a zero with the zone default, which the client then cannot match")
	}

	return nil
}

// unquoteTXT strips the quoting the Engine puts around TXT record data.
//
// go-anxcloud quotes TXT data itself when it looks for a written record in
// the response, so data sent with quotes, whether listed by the Engine or
// typed by the user in the form the Engine shows it, is matched with doubled
// quotes and a write that succeeded is reported as a record not found.
//
// Only TXT is quoted, and only strconv-style quoting is undone: a value that
// does not parse is returned unchanged, because a TXT record can hold anything
// and guessing at it would be worse than leaving it alone.
func unquoteTXT(recordType, rdata string) string {
	if recordType != "TXT" {
		return rdata
	}

	unquoted, err := strconv.Unquote(rdata)
	if err != nil {
		return rdata
	}

	return unquoted
}

// applyRecordChanges writes the flags the user set onto the record read from
// the Engine, leaving everything else as it came back.
func applyRecordChanges(flags *pflag.FlagSet, fields recordFields, r *clouddnsv1.Record) error {
	r.RData = unquoteTXT(r.Type, r.RData)
	changed := 0

	for name, apply := range map[string]func(){
		"name":    func() { r.Name = *fields.name },
		"type":    func() { r.Type = *fields.recordType },
		"rdata":   func() { r.RData = *fields.rdata },
		"region":  func() { r.Region = *fields.region },
		"ttl":     func() { r.TTL = *fields.ttl },
		"comment": func() { r.Comment = fields.comment },
	} {
		if flags.Changed(name) {
			apply()

			changed++
		}
	}

	if changed == 0 {
		return errmap.Usagef("nothing to update: pass at least one field to change")
	}

	// Done after the loop so a --type change in the same call is seen.
	if flags.Changed("rdata") {
		r.RData = unquoteTXT(r.Type, r.RData)
	}

	return checkTTL(r.TTL)
}

// renderRecord writes one record in whichever format was requested.
func renderRecord(w *output.Writer, r *clouddnsv1.Record) error {
	if w.Format().Structured() {
		return w.Object(r)
	}

	headers, row := recordTable(r)
	return w.Table(headers, [][]string{row})
}

func recordTable(r *clouddnsv1.Record) ([]string, []string) {
	columns := recordColumns()
	headers := make([]string, len(columns))
	row := make([]string, len(columns))

	for i, c := range columns {
		headers[i] = c.Name
		row[i] = c.Value(r)
	}

	return headers, row
}
