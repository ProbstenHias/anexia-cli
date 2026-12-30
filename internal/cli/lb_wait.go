package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/apis/common/gs"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func lbValidateWait(cmd *cobra.Command) error {
	timeout, err := cmd.Flags().GetDuration("wait-timeout")
	if err != nil {
		return err
	}
	if timeout <= 0 {
		return errmap.Usagef("--wait-timeout must be greater than zero")
	}
	return nil
}

func lbWait[T any, P lbObject[T]](opts *globalOptions, cmd *cobra.Command, a api.API, spec lbSpec[T], item P, id command.Identity, deleting bool) error {
	wait, err := cmd.Flags().GetBool("wait")
	if err != nil {
		return err
	}
	if !wait {
		if deleting {
			return nil
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "started %s of %s %s\n", cmd.Name(), spec.noun, id)
		return err
	}
	if _, err := command.PathID(spec.noun, id.ID); err != nil {
		return err
	}
	timeout, err := cmd.Flags().GetDuration("wait-timeout")
	if err != nil {
		return err
	}
	return command.Poll(cmd.Context(), cmd.ErrOrStderr(), spec.noun+" "+id.String(), timeout, time.Second, func(pollCtx context.Context) (bool, error) {
		ctx, cancel := opts.Context(pollCtx)
		defer cancel()
		var current T
		spec.identify(&current, id.ID)
		if err := a.Get(ctx, P(&current)); err != nil {
			if deleting && errmap.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}
		if deleting {
			return false, nil
		}
		*item = current
		state := lbResourceState(item)
		if state.ID == "" {
			return false, nil
		}
		if state.StatePending() {
			return false, nil
		}
		if state.StateError() {
			return false, fmt.Errorf("%s %s entered error state %q (%s)", spec.noun, id, state.Text, state.ID)
		}
		return state.StateOK(), nil
	})
}

func lbResourceState(item any) gs.State {
	switch o := item.(type) {
	case *lbLoadBalancer:
		return lbV1State(o.State.State)
	case *lbv1.Backend:
		return lbV1State(o.State)
	case *lbv1.Server:
		return lbV1State(o.State)
	case *lbv1.Frontend:
		return lbV1State(o.State)
	case *lbv1.Bind:
		return lbV1State(o.State)
	case *lbACL:
		return lbV1State(o.State)
	case *lbRule:
		return lbV1State(o.State)
	default:
		return gs.State{}
	}
}

func lbV1State(state gs.State) gs.State {
	switch state.ID {
	case lbv1.Updating.ID, lbv1.NewlyCreated.ID:
		state.Type = gs.StateTypePending
	case lbv1.DeploymentError.ID:
		state.Type = gs.StateTypeError
	case lbv1.Updated.ID, lbv1.Deployed.ID:
		state.Type = gs.StateTypeOK
	}
	if state.Text == "" || state.Text == "Unknown" {
		switch state.ID {
		case "0":
			state.Text = "Updating"
		case "1":
			state.Text = "Updated"
		case "2":
			state.Text = "Deployment Error"
		case "3":
			state.Text = "Deployed"
		case "4":
			state.Text = "Newly Created"
		}
	}
	return state
}
