// Package anx builds go-anxcloud clients from already-resolved settings.
//
// go-anxcloud ships two clients. The generic one in pkg/api works with any
// object in pkg/apis and is the one upstream is migrating to. The legacy
// per-area clients under pkg/ still cover APIs the generic client has no
// objects for, so the CLI needs both. Commands ask for whichever one their
// API area requires; both are built from the same resolved options.
package anx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/client"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

// ErrNoToken is returned when no API token could be resolved from any source.
// It wraps errmap.ErrAuth so the CLI exits with the authentication code.
var ErrNoToken = fmt.Errorf("%w: run 'anexia login', pass --token, or set ANEXIA_TOKEN", errmap.ErrAuth)

// Options carries the fully resolved settings needed to reach the Anexia API.
// It performs no lookups of its own: callers resolve flags, environment, and
// the config file first.
type Options struct {
	Token   string
	BaseURL string
	Timeout time.Duration
	Version string
	Debug   bool
	Notices io.Writer
}

// clientOptions turns the resolved settings into go-anxcloud client options.
func (o Options) clientOptions() ([]client.Option, error) {
	if o.Token == "" {
		return nil, ErrNoToken
	}

	options := []client.Option{client.TokenFromString(o.Token)}
	if o.BaseURL != "" {
		options = append(options, client.BaseURL(o.BaseURL))
	}

	return options, nil
}

// engineHTTPClient keeps API redirects observable as responses. Following one
// can send the token to a login endpoint and replaces the useful 3xx with an
// HTML decode error.

func engineHTTPClient(guardGenericStatus bool, opts Options) *http.Client {
	base := opts.transport()
	var transport http.RoundTripper = errorBodyTransport{next: base, token: opts.Token}
	if guardGenericStatus {
		// The generic API needs the SDK status error, not a repaired body.
		transport = genericStatusTransport{next: base, token: opts.Token}
	}

	return &http.Client{
		Transport: storageRequests{next: transport},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// wrap annotates a construction failure with the base URL in play.
func (o Options) wrap(err error) error {
	if o.BaseURL != "" {
		return fmt.Errorf("creating anexia client with base URL %q: %w", o.BaseURL, err)
	}

	return fmt.Errorf("creating anexia client: %w", err)
}

// NewClient returns a legacy Anexia Engine client, for the API areas the
// generic client has no objects for.
//
// Unlike the generic client this one keeps go-anxcloud's engine-error parsing
// on, because the legacy leaf clients only treat 5xx as a failure themselves
// and rely on that parsing to surface a 4xx at all. See errorBodyTransport for
// what has to be repaired to make it dependable.
func NewClient(opts Options) (client.Client, error) {
	options, err := opts.clientOptions()
	if err != nil {
		return nil, err
	}
	options = append(options, client.WithClient(engineHTTPClient(false, opts)))

	c, err := client.New(options...)
	if err != nil {
		return nil, opts.wrap(err)
	}

	return c, nil
}

// errorBodyTransport guarantees that a failing response carries a JSON body
// naming its status.
//
// go-anxcloud parses an error response by decoding the body into a struct that
// holds the status, and on a decode failure it drops the response and returns a
// bare decode error instead. A bodyless 404, which is the ordinary answer to a
// DELETE of something absent, and an HTML 403 from a proxy in front of the
// Engine both take that path, which leaves the CLI nothing to classify and
// reports a transport-level status as a JSON syntax error. Substituting a
// minimal body keeps the status reachable.
type errorBodyTransport struct {
	next  http.RoundTripper
	token string
}

func (t errorBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.next.RoundTrip(req)
	if err != nil || !failed(res.StatusCode) {
		return res, err
	}

	// Redirects are classified by status alone. Reading their body first can
	// block until the command timeout when a proxy sends headers and keeps a
	// chunked login response open.
	if res.StatusCode >= http.StatusMultipleChoices && res.StatusCode < http.StatusBadRequest {
		_ = res.Body.Close()
		body, marshalErr := errorBody(res)
		if marshalErr != nil {
			return nil, marshalErr
		}

		res.Body = io.NopCloser(bytes.NewReader(body))
		res.ContentLength = int64(len(body))

		return res, nil
	}

	var parsed client.ResponseError
	decodeErr := decodeEngineError(res, &parsed)
	_ = res.Body.Close()
	if err := context.Cause(req.Context()); err != nil {
		return nil, err
	}

	if res.ContentLength >= 0 && errors.Is(decodeErr, context.DeadlineExceeded) {
		return nil, decodeErr
	}
	var body []byte
	if decodeErr == nil && (parsed.ErrorData.Message != "" || len(parsed.ErrorData.Validation) != 0) {
		// Re-encoding the fields the library understands lets this transport
		// return as soon as one complete error value arrives, even when a
		// chunked proxy keeps the response stream open.
		sanitizeEngineError(&parsed, t.token)
		parsed.ErrorData.Code = res.StatusCode
		body, err = json.Marshal(parsed)
	} else {
		body, err = errorBody(res)
	}
	if err != nil {
		return nil, err
	}

	res.Body = io.NopCloser(bytes.NewReader(body))
	res.ContentLength = int64(len(body))

	return res, nil
}

func errorBody(res *http.Response) ([]byte, error) {
	return json.Marshal(map[string]any{
		"error": map[string]any{"code": res.StatusCode, "message": res.Status},
	})
}

// genericStatusTransport closes the error-status gaps in go-anxcloud's generic
// client, which accepts 1xx and exactly 300. The legacy client already rejects
// every non-2xx status itself.
type genericStatusTransport struct {
	token string
	next  http.RoundTripper
}

func (t genericStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.next.RoundTrip(req)
	if err != nil || !failed(res.StatusCode) {
		return res, err
	}

	defer func() { _ = res.Body.Close() }()
	statusErr := api.NewHTTPError(res.StatusCode, req.Method, req.URL, nil)
	// Identity responses can contain credentials other than the request token.
	if strings.HasSuffix(req.URL.Path, identityPath) || res.StatusCode < http.StatusBadRequest {
		return nil, statusErr
	}
	var parsed client.ResponseError
	decodeErr := decodeEngineError(res, &parsed)
	if cause := context.Cause(req.Context()); cause != nil {
		return nil, cause
	}
	if res.ContentLength >= 0 && errors.Is(decodeErr, context.DeadlineExceeded) {
		return nil, decodeErr
	}
	if decodeErr == nil && (parsed.ErrorData.Message != "" || len(parsed.ErrorData.Validation) != 0) {
		sanitizeEngineError(&parsed, t.token)
		return nil, errmap.EngineReason{Cause: statusErr, Status: res.StatusCode, Reason: parsed.ErrorData.Message, Validation: parsed.ErrorData.Validation}
	}
	return nil, statusErr
}

func decodeEngineError(res *http.Response, out *client.ResponseError) error {
	const maxErrorBody = 64 << 10
	if res.ContentLength < 0 {
		// A streaming error may never finish. Close it to unblock the decoder,
		// but let the caller retain the HTTP status if no message arrives.
		const errorReadTimeout = 250 * time.Millisecond
		closed := make(chan struct{})
		timer := time.AfterFunc(errorReadTimeout, func() {
			_ = res.Body.Close()
			close(closed)
		})
		defer func() {
			if !timer.Stop() {
				<-closed
			}
		}()
	}
	var data map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(res.Body, maxErrorBody)).Decode(&data); err != nil {
		return err
	}
	out.ErrorData.Message, out.ErrorData.Validation = errmap.ParseEngineDetails(data)
	return nil
}

func sanitizeEngineError(parsed *client.ResponseError, token string) {
	clean := func(message string) string {
		if token != "" {
			message = strings.ReplaceAll(message, token, "[redacted]")
		}
		return strings.Map(func(r rune) rune {
			if r < ' ' || r == 127 {
				return ' '
			}
			return r
		}, message)
	}
	parsed.ErrorData.Message = clean(parsed.ErrorData.Message)
	if len(parsed.ErrorData.Validation) > 0 {
		validation := make(map[string]string, len(parsed.ErrorData.Validation))
		for field, reason := range parsed.ErrorData.Validation {
			validation[clean(field)] = clean(reason)
		}
		parsed.ErrorData.Validation = validation
	}
}

// failed mirrors the range go-anxcloud treats as an error response, so the
// repair covers every status that would otherwise reach its error parsing.
func failed(status int) bool {
	return status < http.StatusOK || status >= http.StatusMultipleChoices
}

// NewAPI returns the generic Anexia Engine client, which serves every object
// in go-anxcloud's pkg/apis tree.
func NewAPI(opts Options) (api.API, error) {
	options, err := opts.clientOptions()
	if err != nil {
		return nil, err
	}
	options = append(options, client.WithClient(engineHTTPClient(true, opts)))

	a, err := api.NewAPI(api.WithClientOptions(options...))
	if err != nil {
		return nil, opts.wrap(err)
	}

	return a, nil
}
