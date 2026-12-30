package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	v1 "github.com/anexia/go-anxsdk/v1/common"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func newRawAPICommand(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "api <method> <path>",
		Short: "Send a raw request to the configured Engine",
		Long:  "Send a raw request to the configured Engine. Successful responses go to stdout unchanged, regardless of --output. Mutating requests require confirmation.",
		Args:  cobra.ExactArgs(2),
	}
	cmd.ValidArgsFunction = firstCompletion(httpMethodCompletion())
	input := cmd.Flags().String("input", "", "request body file, or - for standard input")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		method := strings.ToUpper(args[0])
		switch method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return errmap.Usagef("unsupported HTTP method; use GET, HEAD, OPTIONS, POST, PUT, PATCH or DELETE")
		}
		if err := validateAPIPath(args[1]); err != nil {
			return err
		}
		hasInput := cmd.Flags().Changed("input")
		if hasInput && *input == "" {
			return errmap.Usagef("--input must name a file or use - for standard input")
		}
		if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
			if *input == "-" && !opts.AssumeYes() {
				return errmap.Usagef("use --yes when standard input supplies the request body")
			}
			path, _, _ := strings.Cut(args[1], "?")
			if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("send %s %q", method, path), opts.AssumeYes()); err != nil {
				return err
			}
		}
		var body io.Reader
		if hasInput {
			data, err := command.ReadInput(cmd.InOrStdin(), *input)
			if err != nil {
				return err
			}
			body = bytes.NewReader(data)
		}
		resolved, err := opts.options(cmd.Flags())
		if err != nil {
			return err
		}
		res, err := resolved.Raw(cmd.Context(), method, args[1], body)
		if err != nil {
			return opts.Fail(explicitBaseURLError(cmd.Flags(), err))
		}
		defer func() { _ = res.Body.Close() }()
		return opts.Fail(writeRawResponse(cmd.OutOrStdout(), res))
	}
	cmd.Example = "  anexia api GET /api/core/v1/location.json"
	return cmd
}

func validateAPIPath(raw string) error {
	bad := errmap.Usagef("use an absolute Engine path such as /api/example, with no authority, fragment, backslash, control character or dot segment")
	if strings.ContainsRune(raw, '#') {
		return bad
	}
	path, query, _ := strings.Cut(raw, "?")
	if strings.ContainsRune(query, ' ') {
		return errmap.Usagef("encode query spaces as %%20 or +")
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return bad
	}
	decodedQuery, err := url.QueryUnescape(query)
	if err != nil || invalidURLText(query) || invalidURLText(decodedQuery) {
		return bad
	}
	for {
		if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || invalidURLText(path) {
			return bad
		}
		for segment := range strings.SplitSeq(path, "/") {
			if segment == "." || segment == ".." {
				return bad
			}
		}
		if path == decoded {
			return nil
		}
		path = decoded
		decoded = decodeNestedPath(path)
	}
}

// After the first decode a stray percent is literal. Decode valid escapes
// beside it so a literal percent cannot hide an encoded traversal.
func decodeNestedPath(path string) string {
	var decoded strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] == '%' && i+2 < len(path) {
			if value, err := url.PathUnescape(path[i : i+3]); err == nil {
				decoded.WriteString(value)
				i += 2
				continue
			}
		}
		decoded.WriteByte(path[i])
	}
	return decoded.String()
}

func invalidURLText(s string) bool {
	return strings.ContainsRune(s, '\\') || strings.ContainsFunc(s, unicode.IsControl)
}

func writeRawResponse(out io.Writer, res *http.Response) error {
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if _, err := io.Copy(out, res.Body); err != nil {
			return fmt.Errorf("copying Engine response: %w", err)
		}
		return nil
	}
	const maxErrorBody = 64 << 10
	body, err := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
	if err != nil {
		return fmt.Errorf("reading Engine error: %w", err)
	}
	return fmt.Errorf("request failed: %w", &v1.APIError{StatusCode: res.StatusCode, Body: string(body)})
}
