package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/apis/common"
	storage "go.anx.io/go-anxcloud/pkg/apis/objectstorage/v2"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type storageBucket struct{ storage.Bucket }

// The SDK decoder drops the lock lifetime and versioning fields.
func (b *storageBucket) DecodeAPIResponse(_ context.Context, data io.Reader) error {
	return json.NewDecoder(data).Decode(&b.Bucket)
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
		b := storageBucket{Bucket: storage.Bucket{Identifier: id}}
		err = a.Get(ctx, &b)
		return b, err
	})
	return resource.Noun("bucket", "buckets", "Work with storage buckets", list, get, bucketCreate(opts, columns), bucketUpdate(opts, columns), bucketDelete(opts))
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
	var name, region, backend, tenant, customer string
	create := command.Create(opts, "bucket", columns, func(ctx context.Context, cmd *cobra.Command) (storageBucket, error) {
		if strings.TrimSpace(name) == "" {
			return storageBucket{}, errmap.Usagef("--name must not be empty")
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return storageBucket{}, err
		}
		regionID, err := storageResolve(ctx, cmd, a, "region", region, &storage.Region{}, func(r *storage.Region) command.Identity { return command.Identity{ID: r.Identifier, Name: r.Name} })
		if err != nil {
			return storageBucket{}, err
		}
		backendID, err := storageResolve(ctx, cmd, a, "backend", backend, &storage.S3Backend{}, func(b *storage.S3Backend) command.Identity { return command.Identity{ID: b.Identifier, Name: b.Name} })
		if err != nil {
			return storageBucket{}, err
		}
		tenantID, err := storageResolve(ctx, cmd, a, "tenant", tenant, &storage.Tenant{}, func(t *storage.Tenant) command.Identity { return command.Identity{ID: t.Identifier, Name: t.Name} })
		if err != nil {
			return storageBucket{}, err
		}
		b := storageBucket{Bucket: storage.Bucket{Name: name, Region: common.PartialResource{Identifier: regionID}, Backend: common.PartialResource{Identifier: backendID}, Tenant: common.PartialResource{Identifier: tenantID}, CustomerIdentifier: customer}}
		err = a.Create(ctx, &b)
		return b, err
	})
	create.Flags().StringVar(&name, "name", "", "bucket name")
	create.Flags().StringVar(&region, "region", "", "region name or identifier")
	create.Flags().StringVar(&backend, "backend", "", "backend name or identifier")
	create.Flags().StringVar(&tenant, "tenant", "", "tenant name or identifier")
	create.Flags().StringVar(&customer, "customer", "", "customer identifier if required by your account")
	command.Required(create, "name", "region", "backend", "tenant")
	return create
}

func bucketUpdate(opts *globalOptions, columns []resource.Column[storageBucket]) *cobra.Command {
	var name string
	var lifetime time.Duration
	update := command.Update(opts, "bucket", columns, func(ctx context.Context, cmd *cobra.Command, input string) (storageBucket, error) {
		if err := command.RequireChanges(cmd, "name", "object-lock-lifetime"); err != nil {
			return storageBucket{}, err
		}
		b := storageBucket{Bucket: storage.Bucket{Name: name}}
		if cmd.Flags().Changed("name") && strings.TrimSpace(name) == "" {
			return b, errmap.Usagef("--name must not be empty")
		}
		if cmd.Flags().Changed("object-lock-lifetime") {
			const day = 24 * time.Hour
			if lifetime < 0 || lifetime > 7*day || lifetime%day != 0 {
				return b, errmap.Usagef("--object-lock-lifetime must be a duration of 0 to 7 whole days (for example 24h)")
			}
			days := int(lifetime / day)
			b.ObjectLockLifetime = &days
		}
		a, err := opts.API(cmd.Flags())
		if err != nil {
			return b, err
		}
		b.Identifier, err = resolveBucket(ctx, cmd, a, input)
		if err != nil {
			return b, err
		}
		err = a.Update(ctx, &b)
		return b, err
	})
	update.Flags().StringVar(&name, "name", "", "new bucket name")
	update.Flags().DurationVar(&lifetime, "object-lock-lifetime", 0, "object lock lifetime, in whole days (for example 24h)")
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
		b := storageBucket{Bucket: storage.Bucket{Identifier: id}}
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
