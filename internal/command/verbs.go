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

// List builds a listing command with a result limit and format-aware output.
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
	return output.Selectable(cmd, false, headers(columns)...)
}

// Get builds a command that reads and renders one resource.
func Get[T any](env Env, noun string, columns []resource.Column[T], get func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	return objectVerb(env, "get", "Get "+noun, "reading "+noun, true, columns, get)
}

// Create builds a command that creates and renders one resource.
func Create[T any](env Env, noun string, columns []resource.Column[T], create func(context.Context, *cobra.Command) (T, error)) *cobra.Command {
	return objectVerb(env, "create", "Create "+noun, "creating "+noun, false, columns, func(ctx context.Context, cmd *cobra.Command, _ string) (T, error) {
		return create(ctx, cmd)
	})
}

// Update builds a command that updates and renders one resource.
func Update[T any](env Env, noun string, columns []resource.Column[T], update func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	return objectVerb(env, "update", "Update "+noun, "updating "+noun, true, columns, update)
}

// DeletionWaitError reports a polling failure after the delete request succeeded.
func DeletionWaitError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("deletion was started, but completion could not be confirmed: %w", err)
}

// Delete confirms removal and reports either its completion or its start.
func Delete(env Env, noun string, async bool, identify func(context.Context, *cobra.Command, string) (Identity, error), remove func(context.Context, *cobra.Command, string) error) *cobra.Command {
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
		message := "deleted"
		if waited, err := cmd.Flags().GetBool("wait"); async && (err != nil || !waited) {
			message = "started deletion of"
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s %s\n", message, noun, item)
		return err
	})
}

func objectVerb[T any](env Env, name, help, action string, takesID bool, columns []resource.Column[T], call func(context.Context, *cobra.Command, string) (T, error)) *cobra.Command {
	cmd := verb(name, help, takesID, func(cmd *cobra.Command, args []string) error {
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
	return output.Selectable(cmd, name == "create" || name == "update", headers(columns)...)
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
		Args:              validate,
		RunE:              run,
		ValidArgsFunction: cobra.NoFileCompletions,
	}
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
