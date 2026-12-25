package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"
	clouddnsv1 "go.anx.io/go-anxcloud/pkg/apis/clouddns/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newDNSRecordCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Group("record", "Work with CloudDNS records")
	cmd.Aliases = []string{"records"}
	list, get, create, update, remove := newDNSRecordListCommand(opts), newDNSRecordGetCommand(opts), newDNSRecordCreateCommand(opts), newDNSRecordUpdateCommand(opts), newDNSRecordDeleteCommand(opts)
	zones, records := zonesCompletion(opts), recordsCompletion(opts)
	types := command.CompleteValues("A", "AAAA", "CAA", "CNAME", "MX", "NS", "PTR", "SOA", "SRV", "TXT")
	list.ValidArgsFunction = firstCompletion(zones)
	create.ValidArgsFunction = positionalCompletions(zones, nil, types)
	for _, entry := range []*cobra.Command{get, update, remove} {
		entry.ValidArgsFunction = positionalCompletions(zones, records, func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
			if common.IsEngineIdentifier(args[1]) {
				return cobra.NoFileCompletions(cmd, args, prefix)
			}
			return types(cmd, args, prefix)
		})
	}
	for _, entry := range []*cobra.Command{list, update} {
		registerCompletion(entry, "type", types)
	}
	cmd.AddCommand(list, get, create, update, remove)
	return cmd
}

func recordColumns() []resource.Column[clouddnsv1.Record] {
	return []resource.Column[clouddnsv1.Record]{
		{Name: "identifier", Value: func(r *clouddnsv1.Record) string { return r.Identifier }},
		{Name: "name", Value: func(r *clouddnsv1.Record) string { return recordName(r.Name) }},
		{Name: "type", Value: func(r *clouddnsv1.Record) string { return r.Type }},
		{Name: "rdata", Value: func(r *clouddnsv1.Record) string { return r.RData }},
		{Name: "ttl", Value: func(r *clouddnsv1.Record) string { return strconv.Itoa(r.TTL) }},
	}
}

func newDNSRecordListCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use: "list <zone>", Short: "List records", ValidArgsFunction: cobra.NoFileCompletions,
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
		headers := recordHeaders()
		return resource.RenderList(cmd, w, "records", records, headers, func(r *clouddnsv1.Record) []string {
			return recordRow(r)
		})
	}
	return output.Selectable(cmd, false, recordHeaders()...)
}

func newDNSRecordGetCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use: "get <zone> <record-id> | <zone> <name> <type>", Short: "Get a record",
		Args: recordSelectorArgs, ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateRecordSelector(args); err != nil {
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
			r, err := findRecord(ctx, a, args[0], args[1:]...)
			if err != nil {
				return opts.Fail(fmt.Errorf("reading record in %q: %w", args[0], err))
			}
			return renderRecord(w, r)
		},
	}
	cmd.Example = "  anexia dns record get example.com www A"
	return output.Selectable(cmd, false, recordHeaders()...)
}

func recordSelectorArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.RangeArgs(2, 3)(cmd, args); err != nil {
		return errmap.Usage(err)
	}
	return nil
}

func validateRecordSelector(args []string) error {
	if err := resource.ValidateIdentifier("zone", args[0]); err != nil {
		return err
	}
	if len(args) == 2 {
		return resource.ValidateIdentifier("record", args[1])
	}
	if err := validateRecordName(args[1]); err != nil {
		return err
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

func validateRecordName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errmap.Usagef(`record name cannot be blank; use "@" for the zone apex`)
	}
	return nil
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
		ttl:        flags.Int("ttl", 0, "time to live in seconds"),
		comment:    flags.String("comment", "", "comment stored with the record"),
	}
}

func newDNSRecordCreateCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use: "create <zone> <name> <type> <data>", Short: "Create a record", ValidArgsFunction: cobra.NoFileCompletions,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 4 {
				return errmap.Usagef("specify a zone, name, type and data")
			}
			return nil
		},
	}
	flags := cmd.Flags()
	region := flags.String("region", "", "region the record applies to")
	// go-anxcloud finds the created record by TTL too, so the CLI always sends one.
	ttl := flags.Int("ttl", defaultTTL, "time to live in seconds")
	comment := flags.String("comment", "", "comment stored with the record")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := resource.ValidateIdentifier("zone", args[0]); err != nil {
			return err
		}
		if err := validateRecordName(args[1]); err != nil {
			return err
		}
		if strings.TrimSpace(args[2]) == "" {
			return errmap.Usagef("record type cannot be empty")
		}
		if strings.TrimSpace(args[3]) == "" {
			return errmap.Usagef("record data cannot be empty")
		}
		if err := checkTTL(*ttl); err != nil {
			return err
		}
		kind := strings.ToUpper(args[2])
		r := clouddnsv1.Record{ZoneName: args[0], Name: args[1], Type: kind, RData: unquoteTXT(kind, args[3]), Region: *region, TTL: *ttl}
		if flags.Changed("comment") {
			r.Comment = comment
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
		if err := a.Create(ctx, &r); err != nil {
			return opts.Fail(fmt.Errorf("creating record in %q: %w", args[0], err))
		}
		return renderRecord(w, &r)
	}
	cmd.Example = "  anexia dns record create example.com www A 192.0.2.10"
	return output.Selectable(cmd, true, recordHeaders()...)
}

func newDNSRecordUpdateCommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update <zone> <record-id> | <zone> <name> <type>",
		Short: "Update a record",
		Args:  recordSelectorArgs, ValidArgsFunction: cobra.NoFileCompletions,
	}

	flags := cmd.Flags()
	fields := registerRecordFields(flags)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validateRecordSelector(args); err != nil {
			return err
		}
		if flags.Changed("name") {
			if err := validateRecordName(*fields.name); err != nil {
				return err
			}
		}
		if flags.Changed("type") && strings.TrimSpace(*fields.recordType) == "" {
			return errmap.Usagef("--type cannot be blank")
		}
		if flags.Changed("rdata") && strings.TrimSpace(*fields.rdata) == "" {
			return errmap.Usagef("--rdata cannot be blank")
		}
		if err := applyRecordChanges(flags, fields, &clouddnsv1.Record{TTL: defaultTTL}); err != nil {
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

		found, err := findRecord(ctx, a, args[0], args[1:]...)
		if err != nil {
			return opts.Fail(fmt.Errorf("reading record %q in %q: %w", strings.Join(args[1:], " "), args[0], err))
		}

		if err := applyRecordChanges(flags, fields, found); err != nil {
			return err
		}

		found.ZoneName = args[0]
		if err := a.Update(ctx, found); err != nil {
			return opts.Fail(fmt.Errorf("updating record %q: %w", found.Identifier, err))
		}

		return renderRecord(w, found)
	}

	cmd.Example = "  anexia dns record update example.com www A --ttl 300"
	return output.Selectable(cmd, true, recordHeaders()...)
}

func newDNSRecordDeleteCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use: "delete <zone> <record-id> | <zone> <name> <type>", Short: "Delete a record", Args: recordSelectorArgs, ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateRecordSelector(args); err != nil {
				return err
			}
			a, err := opts.API(cmd.Flags())
			if err != nil {
				return err
			}
			ctx, cancel := opts.Context(cmd.Context())
			r, err := findRecord(ctx, a, args[0], args[1:]...)
			cancel()
			if err != nil {
				return opts.Fail(fmt.Errorf("reading record in %q: %w", args[0], err))
			}
			item := command.Identity{Name: recordName(r.Name), ID: r.Identifier}
			if err := resource.ValidateIdentifier("record", item.ID); err != nil {
				return err
			}
			if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Delete record %s %s %s in zone %q?", item, r.Type, recordDataLabel(r), args[0]), opts.AssumeYes()); err != nil {
				return err
			}
			ctx, cancel = opts.Context(cmd.Context())
			defer cancel()
			r.ZoneName = args[0]
			if err := a.Destroy(ctx, r); err != nil {
				return opts.Fail(fmt.Errorf("deleting record %s: %w", item, err))
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "deleted record %s\n", item)
			return err
		},
	}
}

// listRecords fetches the zone's unpaginated record listing.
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
	var candidates []string
	var found *clouddnsv1.Record
	for i := range records {
		r := &records[i]
		if len(selector) == 1 && strings.EqualFold(r.Identifier, selector[0]) ||
			len(selector) == 2 && strings.EqualFold(recordName(r.Name), selector[0]) && strings.EqualFold(r.Type, selector[1]) {
			candidates = append(candidates, fmt.Sprintf("%s (%s)", r.Identifier, recordDataLabel(r)))
			found = r
		}
	}
	if len(candidates) > 1 {
		return nil, errmap.Usagef("multiple records match in zone %q; use a record ID: %s", scope, strings.Join(candidates, ", "))
	}
	if found == nil {
		return nil, fmt.Errorf("%w: no matching record in zone %q", api.ErrNotFound, scope)
	}
	return found, nil
}

func recordDataLabel(r *clouddnsv1.Record) string {
	data := strconv.Quote(r.RData)
	if r.Region != "" {
		data += ", region " + strconv.Quote(r.Region)
	}
	return data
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
	r.Name = recordName(r.Name)
	r.RData = unquoteTXT(r.Type, r.RData)
	changed := 0

	for name, apply := range map[string]func(){
		"name":    func() { r.Name = *fields.name },
		"type":    func() { r.Type = strings.ToUpper(*fields.recordType) },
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

	return w.Table(recordHeaders(), [][]string{recordRow(r)})
}

func recordHeaders() []string {
	columns := recordColumns()
	headers := make([]string, len(columns))
	for i, c := range columns {
		headers[i] = c.Name
	}
	return headers
}

func recordRow(r *clouddnsv1.Record) []string {
	columns := recordColumns()
	row := make([]string, len(columns))

	for i, c := range columns {
		row[i] = c.Value(r)
	}

	return row
}

func recordsCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, _ string) ([]command.Identity, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		items, err := listRecords(ctx, a, &clouddnsv1.Record{ZoneName: args[0]})
		matches := make([]command.Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, command.Identity{ID: item.Identifier, Name: recordName(item.Name), CompleteID: true})
		}
		return matches, err
	})
}
