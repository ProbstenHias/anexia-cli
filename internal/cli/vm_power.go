package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/client"
	"go.anx.io/go-anxcloud/pkg/vsphere/powercontrol"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func newVMPower(opts *globalOptions, verb, help string, request powercontrol.Request, interrupts bool) *cobra.Command {
	cmd := &cobra.Command{
		Use: verb + " <name-or-id>", Short: help, Args: cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	wait, timeout := command.WaitFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *wait && *timeout <= 0 {
			return errmap.Usagef("--wait-timeout must be greater than zero")
		}
		ctx, cancel := opts.Context(cmd.Context())
		id, err := vmPath(ctx, cmd, opts, args[0])
		cancel()
		if err != nil {
			return opts.Fail(fmt.Errorf("resolving VM %q: %w", args[0], err))
		}
		if interrupts {
			if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Confirm %s of VM %q?", verb, args[0]), opts.AssumeYes()); err != nil {
				return err
			}
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return err
		}
		ctx, cancel = opts.Context(cmd.Context())
		task, err := powercontrol.NewAPI(c).Set(ctx, id, request)
		cancel()
		if err != nil {
			return opts.Fail(fmt.Errorf("requesting %s for VM %q: %w", verb, args[0], err))
		}
		message := "started"
		if *wait {
			if err := waitVMPower(cmd, opts, c, id, task, *timeout); err != nil {
				return fmt.Errorf("waiting for VM %s: %w", verb, err)
			}
			message = "completed"
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s for VM %q\n", message, verb, args[0])
		return err
	}
	if verb == "restart" {
		cmd.Example = "  anexia vm restart web-01 --wait --wait-timeout 5m"
	}
	return cmd
}

func waitVMPower(cmd *cobra.Command, opts *globalOptions, c client.Client, id string, task powercontrol.Task, timeout time.Duration) error {
	if task.Progress == 100 {
		return nil
	}
	if task.TaskIdentifier == "" {
		return errors.New("missing power task identifier in Engine response")
	}
	taskID, err := command.PathID("power task", task.TaskIdentifier)
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/api/vsphere/v1/powercontrol.json/%s/tasks/%s/info", c.BaseURL(), id, taskID)
	return command.Poll(cmd.Context(), cmd.ErrOrStderr(), "VM power task", timeout, 5*time.Second, func(ctx context.Context) (bool, error) {
		ctx, cancel := opts.Context(ctx)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
		if err != nil {
			return false, err
		}
		res, err := c.Do(req)
		if errmap.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		defer func() { _ = res.Body.Close() }()
		var state powercontrol.Task
		if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
			return false, err
		}
		if state.Error != "" {
			return false, fmt.Errorf("%w: %s", powercontrol.ErrSet, state.Error)
		}
		return state.Progress == 100, nil
	})
}
