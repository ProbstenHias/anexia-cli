package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type storageBucket struct {
	storage.Bucket
	Description        string   `json:"description,omitempty"`
	ObjectLockLifetime *float64 `json:"object_lock_lifetime,omitempty"`
}

// The SDK decoder drops the lock lifetime and versioning fields.
func (b *storageBucket) DecodeAPIResponse(_ context.Context, data io.Reader) error {
	return json.NewDecoder(data).Decode(b)
}

func bucketIdentity(b *storageBucket) command.Identity {
	return command.Identity{ID: b.Identifier, Name: b.Name}
}

func newStorageBucket(opts *globalOptions) *cobra.Command {
	columns := []resource.Column[storageBucket]{
		{Name: "name", Value: func(b *storageBucket) string { return b.Name }},
		{Name: "identifier", Value: func(b *storageBucket) string { return b.Identifier }},
		{Name: "objects", Value: func(b *storageBucket) string {
			n, err := b.GetObjectCount()
			if err != nil || b.ObjectCount == nil {
				return "-"
			}
			return strconv.FormatFloat(n, 'f', -1, 64)
		}},
		{Name: "size", Value: func(b *storageBucket) string {
			n, err := b.GetObjectSize()
			if err != nil || b.ObjectSize == nil {
				return "-"
			}
			return bucketSize(n)
		}},
	}
	list := command.List(opts, "buckets", columns, func(ctx context.Context, cmd *cobra.Command, limit int) ([]storageBucket, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return command.Walk(ctx, cmd.ErrOrStderr(), limit, command.LegacyPage[storageBucket](a, &storageBucket{}))
	})
	get := command.Get(opts, "bucket", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storageBucket, error) {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageBucket{}, err
		}
		id, err := resolveBucket(ctx, cmd, a, input)
		if err != nil {
			return storageBucket{}, err
		}
		b := storageBucket{Identifier: id}
		err = a.Get(ctx, &b)
		return b, err
	})
	group := resource.Noun("bucket", "buckets", "Work with storage buckets", list, get, bucketCreate(opts, columns), bucketUpdate(opts, columns), bucketDelete(opts))
	completeStorageSelectors(group, storageCompletion(opts, &storageBucket{}, bucketIdentity))
	return group
}

func bucketSize(n float64) string {
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		if n < 1024 || unit == "EiB" {
			return fmt.Sprintf("%.4g %s", n, unit)
		}
		n /= 1024
	}
	return "-"
}

func resolveBucket(ctx context.Context, cmd *cobra.Command, a api.API, input string) (string, error) {
	id, err := storageResolve(ctx, cmd, a, "bucket", input, &storageBucket{}, bucketIdentity)
	if err != nil {
		return "", err
	}
	// The legacy client encodes the URL itself but joins path segments first.
	if _, err := command.PathID("bucket", id); err != nil {
		return "", err
	}
	return id, nil
}

func bucketCreate(opts *globalOptions, columns []resource.Column[storageBucket]) *cobra.Command {
	var name, region, backend, tenant string
	var flags bucketWriteFlags
	create := command.Create(opts, "bucket", columns, func(ctx context.Context, cmd *cobra.Command) (storageBucket, error) {
		if err := storageTextFlags(cmd, "name", "region", "backend", "tenant"); err != nil {
			return storageBucket{}, err
		}
		body, err := flags.body(cmd)
		if err != nil {
			return storageBucket{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageBucket{}, err
		}
		regionID, err := storageResolve(ctx, cmd, a, "region", region, &storage.Region{}, storageRegionIdentity)
		if err != nil {
			return storageBucket{}, err
		}
		backendID, err := storageResolve(ctx, cmd, a, "backend", backend, &storage.S3Backend{}, storageBackendIdentity)
		if err != nil {
			return storageBucket{}, err
		}
		tenantID, err := storageResolve(ctx, cmd, a, "tenant", tenant, &storage.Tenant{}, tenantIdentity)
		if err != nil {
			return storageBucket{}, err
		}
		body["name"], body["region"], body["backend"], body["tenant"] = name, regionID, backendID, tenantID
		if flags.lifetime > 0 {
			question := fmt.Sprintf("Create bucket %q with object lock? The lock cannot be disabled later.", name)
			if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
				return storageBucket{}, err
			}
			var cancel context.CancelFunc
			ctx, cancel = opts.Context(cmd.Context())
			defer cancel()
		}
		var b storageBucket
		err = a.Create(ctx, &storageWrite{IdentifiedObject: &b, body: body, result: &b})
		if err == nil && b.Name != "" && b.Name != name {
			// A failed notice must not hide the created bucket.
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Engine assigned bucket name %q.\n", b.Name)
		}
		return b, err
	})
	create.Flags().StringVar(&name, "name", "", "bucket name prefix (the Engine appends a suffix)")
	create.Flags().StringVar(&region, "region", "", "region name or identifier")
	create.Flags().StringVar(&backend, "backend", "", "backend name or identifier")
	create.Flags().StringVar(&tenant, "tenant", "", "tenant name or identifier")
	registerCompletion(create, "backend", storageCompletion(opts, &storage.S3Backend{}, storageBackendIdentity))
	registerCompletion(create, "tenant", storageCompletion(opts, &storage.Tenant{}, tenantIdentity))
	registerCompletion(create, "region", storageCompletion(opts, &storage.Region{}, storageRegionIdentity))
	flags.register(create)
	command.Required(create, "name", "region", "backend", "tenant")
	create.Example = "  anexia storage bucket create --name assets --region anx-anx04-sc --backend Europe --tenant storefront"
	return create
}

type bucketWriteFlags struct {
	description string
	versioning  bool
	lifetime    time.Duration
}

func (f *bucketWriteFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.description, "description", "", "bucket description")
	cmd.Flags().BoolVar(&f.versioning, "versioning", false, "enable or disable versioning")
	cmd.Flags().DurationVar(&f.lifetime, "object-lock-lifetime", 0, "object lock lifetime in whole days, such as 24h (maximum 168h); can only be enabled at creation and cannot be disabled once enabled")
}

func (f bucketWriteFlags) body(cmd *cobra.Command) (map[string]any, error) {
	body := make(map[string]any)
	if cmd.Flags().Changed("description") {
		body["description"] = f.description
	}
	if cmd.Flags().Changed("versioning") {
		body["versioning_active"] = f.versioning
	}
	if cmd.Flags().Changed("object-lock-lifetime") {
		const day = 24 * time.Hour
		if f.lifetime < 0 || f.lifetime > 7*day || f.lifetime%day != 0 {
			return nil, errmap.Usagef("--object-lock-lifetime must be 0 to 7 whole days, such as 24h or 168h")
		}
		body["object_lock_lifetime"] = int(f.lifetime / day)
	}
	return body, nil
}

func bucketUpdate(opts *globalOptions, columns []resource.Column[storageBucket]) *cobra.Command {
	var flags bucketWriteFlags
	update := command.Update(opts, "bucket", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storageBucket, error) {
		if err := command.RequireChanges(cmd, "description", "versioning", "object-lock-lifetime"); err != nil {
			return storageBucket{}, err
		}
		body, err := flags.body(cmd)
		if err != nil {
			return storageBucket{}, err
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageBucket{}, err
		}
		id, err := resolveBucket(ctx, cmd, a, input)
		if err != nil {
			return storageBucket{}, err
		}
		b := storageBucket{Identifier: id}
		err = a.Update(ctx, &storageWrite{IdentifiedObject: &b, body: body, result: &b})
		return b, err
	})
	flags.register(update)
	update.Example = "  anexia storage bucket update assets-a1b2c3 --versioning"
	return update
}

func bucketDelete(opts *globalOptions) *cobra.Command {
	var withContents bool
	cmd := &cobra.Command{Use: "delete <name-or-id>", Short: "Delete a bucket", Args: cobra.ExactArgs(1), ValidArgsFunction: cobra.NoFileCompletions}
	cmd.Flags().BoolVar(&withContents, "with-contents", false, "permanently delete all objects before deleting the bucket")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, cancel := opts.Context(cmd.Context())
		id, err := resolveBucket(ctx, cmd, a, args[0])
		if err != nil {
			cancel()
			return opts.Fail(fmt.Errorf("resolving bucket: %w", err))
		}
		b := storageBucket{Identifier: id}
		err = a.Get(ctx, &b)
		cancel()
		if err != nil {
			return opts.Fail(fmt.Errorf("reading bucket %q: %w", id, err))
		}
		identity := bucketIdentity(&b)
		identity.ID = id
		question := fmt.Sprintf("Delete bucket %s?", identity)
		if withContents {
			question += " Warning: all objects are lost."
		}
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return err
		}
		ctx, cancel = opts.Context(cmd.Context())
		defer cancel()
		message := "deleted"
		b.Identifier = id
		if withContents {
			err = b.EmptyAndDelete(ctx, a)
			message = "started deletion of"
		} else {
			err = a.Destroy(ctx, &b)
		}
		if err != nil {
			return opts.Fail(fmt.Errorf("deleting bucket %s: %w", identity, err))
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "%s bucket %s\n", message, identity)
		return err
	}
	return cmd
}
