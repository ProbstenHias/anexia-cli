package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/api"
	"golang.org/x/term"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func newLoginCommand(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Example: "  anexia login < token.txt",
		Use:     "login", Short: "Verify and save an Anexia API token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token, err := loginToken(cmd)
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
			name, account, err := stored.LoginAccount(accountOverride(cmd, os.Getenv("ANEXIA_ACCOUNT")))
			if err != nil {
				return err
			}
			endpoint := config.OverrideBaseURL(account.APIBaseURL, os.Getenv("ANEXIA_API_BASE_URL"), cmd.Flags())
			sdk, err := anx.NewSDK(opts.engineOptions(token, endpoint))
			if err != nil {
				return explicitBaseURLError(cmd.Flags(), err)
			}
			ctx, cancel := opts.Context(cmd.Context())
			defer cancel()
			if _, err := sdk.V1().Core().Locations().List(ctx, paging.NewParams(1, 1), core.LocationListParams{}); err != nil {
				return opts.Fail(loginVerificationError{cause: err, token: token})
			}
			account.APIBaseURL = endpoint
			where, err := opts.saveLogin(path, name, stored, account, token)
			if where == "" {
				return err
			}
			_, noticeErr := fmt.Fprintf(cmd.ErrOrStderr(), "verified and saved your API token for account %q in %s\n", name, where)
			return errors.Join(err, noticeErr)
		},
	}
}

func loginToken(cmd *cobra.Command) (string, error) {
	if cmd.Flags().Changed("token") {
		token, err := cmd.Flags().GetString("token")
		if err != nil {
			return "", err
		}
		token = strings.TrimSpace(token)
		if token == "" {
			return "", errmap.Usagef("--token must not be empty")
		}
		return token, nil
	}
	in, notices := cmd.InOrStdin(), cmd.ErrOrStderr()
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

type loginVerificationError struct {
	cause error
	token string
}

func (e loginVerificationError) Error() string {
	// The Engine can echo credentials in its response body.
	const prefix = "verifying API token: "
	var status int
	if response, ok := errors.AsType[*common.APIError](e.cause); ok {
		status = response.StatusCode
	} else if response, ok := errors.AsType[api.HTTPError](e.cause); ok {
		status = response.StatusCode()
	}
	if status != 0 {
		message := fmt.Sprintf("%sHTTP %d %s", prefix, status, http.StatusText(status))
		if errmap.ExitCode(e.cause) == errmap.ExitAuth {
			message += "; check the token and API base URL"
		}
		return message
	}
	cause := e.cause
	if transport, ok := errors.AsType[*url.Error](cause); ok {
		cause = transport.Err
	}
	return prefix + strings.ReplaceAll(cause.Error(), e.token, "[redacted]")
}

func (e loginVerificationError) Unwrap() error { return e.cause }

func (e loginVerificationError) Is(target error) bool { return target == errmap.ErrAuthAdvice }
