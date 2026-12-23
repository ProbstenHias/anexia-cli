package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

// ReadInput reads a file or standard input when path is "-".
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

// Required marks registered flags in help and reports omissions as usage errors.
func Required(cmd *cobra.Command, names ...string) {
	for _, name := range names {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err)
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
}

// RequireChanges reports a usage error if none of the named flags was set.
func RequireChanges(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		if cmd.Flags().Changed(name) {
			return nil
		}
	}
	return errmap.Usagef("nothing to update")
}

// WaitFlags registers the optional completion wait and its deadline.
func WaitFlags(cmd *cobra.Command) (*bool, *time.Duration) {
	return cmd.Flags().Bool("wait", false, "wait for completion"),
		cmd.Flags().Duration("wait-timeout", 15*time.Minute, "maximum time to wait for completion")
}

// ErrWaitTimeout distinguishes a completion deadline from a request timeout.
var ErrWaitTimeout = errors.New("wait timeout")

// Poll checks immediately and then at interval until completion or cancellation.
// Transient request errors do not end the wait; the last one is reported if it times out.
func Poll(parent context.Context, notices io.Writer, what string, timeout, interval time.Duration, check func(context.Context) (bool, error)) (err error) {
	if timeout <= 0 {
		return errmap.Usagef("--wait-timeout must be greater than zero")
	}
	if interval <= 0 {
		return fmt.Errorf("%w: poll interval must be greater than zero", errmap.ErrUsage)
	}
	ctx, cancel := context.WithTimeoutCause(parent, timeout, ErrWaitTimeout)
	defer cancel()
	var transient error
	defer func() {
		// net/http reports the context's cause, not DeadlineExceeded, for a request cut off by the deadline.
		expired := errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrWaitTimeout)
		if expired && errors.Is(context.Cause(ctx), ErrWaitTimeout) {
			err = fmt.Errorf("waiting for %s: %w after %s, the --wait-timeout limit (%w)", what, ErrWaitTimeout, timeout, context.DeadlineExceeded)
			if transient != nil {
				err = fmt.Errorf("%w; last check failed: %v", err, transient) //nolint:errorlint // the timeout decides the exit code
			}
		}
	}()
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
		if err != nil && (ctx.Err() != nil || !errmap.IsTransient(err)) {
			return err
		}
		transient = err
		if err == nil && done {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return ctx.Err()
}
