package command

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func ReadInput(in io.Reader, path string) ([]byte, error) {
	if path == "" {
		return nil, errmap.Usagef("--file is required")
	}
	if path == "-" {
		data, err := io.ReadAll(in)
		if err != nil {
			return nil, fmt.Errorf("reading standard input: %w", err)
		}
		return data, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // The caller explicitly chose this input file.
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return data, nil
}

func Required(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		if err := cmd.MarkFlagRequired(name); err != nil {
			return err
		}
		cmd.Flags().Lookup(name).Usage += " (required)"
	}
	previous := cmd.PreRunE
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := cmd.ValidateRequiredFlags(); err != nil {
			return errmap.Usage(err)
		}
		if previous != nil {
			return previous(cmd, args)
		}
		if cmd.PreRun != nil {
			cmd.PreRun(cmd, args)
		}
		return nil
	}
	return nil
}

func WaitFlags(cmd *cobra.Command) (*bool, *time.Duration) {
	return cmd.Flags().Bool("wait", false, "wait for completion"),
		cmd.Flags().Duration("wait-timeout", 15*time.Minute, "maximum time to wait for completion")
}

func Poll(parent context.Context, notices io.Writer, what string, timeout, interval time.Duration, check func(context.Context) (bool, error)) error {
	if timeout <= 0 {
		return errmap.Usagef("--wait-timeout must be greater than zero")
	}
	if interval <= 0 {
		return fmt.Errorf("%w: poll interval must be greater than zero", errmap.ErrUsage)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(notices, "waiting for %s\n", what); err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		done, err := check(ctx)
		if err != nil {
			return err
		}
		if done {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return ctx.Err()
}
