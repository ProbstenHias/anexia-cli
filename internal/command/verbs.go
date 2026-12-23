package command

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/output"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

// Env is the subset of global options used by resource verbs.
type Env interface {
	Writer(io.Writer) (*output.Writer, error)
	Context(context.Context) (context.Context, context.CancelFunc)
	Fail(error) error
	AssumeYes() bool
}

func List[T any](env Env, plural string, columns []resource.Column[T], fetch func(context.Context, *cobra.Command, int) ([]T, error)) *cobra.Command {
	var limit int
	cmd := verb("list", "List "+plural, false, func(cmd *cobra.Command, _ []string) error {
		if limit < 0 {
			return errmap.Usagef("--limit must not be negative")
		}
		w, err := env.Writer(cmd.OutOrStdout())
		if err != nil {
			return err
		}
		ctx, cancel := env.Context(cmd.Context())
		defer cancel()
		items, err := fetch(ctx, cmd, limit)
		if err != nil {
			return env.Fail(fmt.Errorf("listing %s: %w", plural, err))
		}
		return resource.RenderList(cmd, w, plural, items, headers(columns), func(item *T) []string { return row(columns, item) })
	})
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum results (0 means all)")
	return cmd
}

func Get[T any](env Env, noun string, columns []resource.Column[T], get func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	return objectVerb(env, "get", "Get "+noun, "reading "+noun, true, columns, get)
}

func Create[T any](env Env, noun string, columns []resource.Column[T], create func(context.Context, *cobra.Command) (T, error)) *cobra.Command {
	return objectVerb(env, "create", "Create "+noun, "creating "+noun, false, columns, func(ctx context.Context, cmd *cobra.Command, _ string) (T, error) {
		return create(ctx, cmd)
	})
}

func Update[T any](env Env, noun string, columns []resource.Column[T], update func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	return objectVerb(env, "update", "Update "+noun, "updating "+noun, true, columns, update)
}

func Delete(env Env, noun string, identify func(context.Context, *cobra.Command, string) (Identity, error), remove func(context.Context, *cobra.Command, string) error) *cobra.Command {
	return verb("delete", "Delete "+noun, true, func(cmd *cobra.Command, args []string) error {
		ctx, cancel := env.Context(cmd.Context())
		item, err := identify(ctx, cmd, args[0])
		cancel()
		if err != nil {
			return env.Fail(fmt.Errorf("reading %s %q: %w", noun, args[0], err))
		}
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Delete %s %s?", noun, item), env.AssumeYes()); err != nil {
			return err
		}
		ctx, cancel = env.Context(cmd.Context())
		defer cancel()
		if err := remove(ctx, cmd, item.ID); err != nil {
			return env.Fail(fmt.Errorf("deleting %s %s: %w", noun, item, err))
		}
		return nil
	})
}

func objectVerb[T any](env Env, name, help, action string, takesID bool, columns []resource.Column[T], call func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	return verb(name, help, takesID, func(cmd *cobra.Command, args []string) error {
		w, err := env.Writer(cmd.OutOrStdout())
		if err != nil {
			return err
		}
		ctx, cancel := env.Context(cmd.Context())
		defer cancel()
		var input string
		if takesID {
			input = args[0]
		}
		item, err := call(ctx, cmd, input)
		if err != nil {
			if takesID {
				return env.Fail(fmt.Errorf("%s %q: %w", action, input, err))
			}
			return env.Fail(fmt.Errorf("%s: %w", action, err))
		}
		if w.Format().Structured() {
			return w.Object(item)
		}
		return w.Table(headers(columns), [][]string{row(columns, &item)})
	})
}

func verb(name, help string, takesID bool, run func(*cobra.Command, []string) error) *cobra.Command {
	var validate cobra.PositionalArgs = cobra.NoArgs
	if takesID {
		name += " <name-or-id>"
		validate = cobra.ExactArgs(1)
	}
	cmd := &cobra.Command{
		Use:               name,
		Short:             help,
		Args:              func(cmd *cobra.Command, args []string) error { return errmap.Usage(validate(cmd, args)) },
		RunE:              run,
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return errmap.Usage(err) })
	return cmd
}

func headers[T any](columns []resource.Column[T]) []string {
	values := make([]string, len(columns))
	for i, c := range columns {
		values[i] = c.Name
	}
	return values
}

func row[T any](columns []resource.Column[T], item *T) []string {
	values := make([]string, len(columns))
	for i, c := range columns {
		values[i] = c.Value(item)
	}
	return values
}
