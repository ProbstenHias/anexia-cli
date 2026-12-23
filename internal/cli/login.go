package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func newLoginCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use: "login", Short: "Verify and save an Anexia API token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token, err := loginToken(cmd.InOrStdin(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			path, err := config.Path(opts.configPath)
			if err != nil {
				return err
			}
			stored, err := config.Load(path)
			if err != nil {
				return err
			}
			resolved, err := opts.resolve(cmd.Flags())
			if err != nil {
				return err
			}
			sdk, err := anx.NewSDK(anx.Options{Token: token, BaseURL: resolved.APIBaseURL})
			if err != nil {
				return explicitBaseURLError(cmd.Flags(), err)
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			if _, err := sdk.V1().Core().Locations().List(ctx, paging.NewParams(1, 1), core.LocationListParams{}); err != nil {
				return opts.Fail(loginVerificationError{cause: err})
			}
			stored.Token = token
			if stored.APIBaseURL == "" {
				stored.APIBaseURL = resolved.APIBaseURL
			}
			if err := config.Save(path, stored); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.ErrOrStderr(), "verified and saved your API token")
			return err
		},
	}
}

func loginToken(in io.Reader, notices io.Writer) (string, error) {
	var data []byte
	var err error
	if file, ok := in.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if _, err := fmt.Fprint(notices, "Anexia API token: "); err != nil {
			return "", err
		}
		data, err = term.ReadPassword(int(file.Fd()))
		if _, lineErr := fmt.Fprintln(notices); err == nil {
			err = lineErr
		}
	} else {
		data, err = io.ReadAll(in)
	}
	if err != nil {
		return "", fmt.Errorf("reading API token: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", errmap.Usagef("enter an API token or supply it on standard input")
	}
	return token, nil
}

type loginVerificationError struct{ cause error }

func (e loginVerificationError) Error() string {
	// The Engine can echo credentials in its response body.
	if errmap.ExitCode(e.cause) == errmap.ExitAuth {
		return "verifying API token: the Engine rejected the token"
	}
	return "verifying API token: request failed"
}

func (e loginVerificationError) Unwrap() error { return e.cause }
