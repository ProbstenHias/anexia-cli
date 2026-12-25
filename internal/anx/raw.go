package anx

import (
	"context"
	"errors"
	"io"
	"net/http"

	"go.anx.io/go-anxcloud/pkg/client"
)

// Raw sends a request to a validated absolute path under the configured Engine base.
func (o Options) Raw(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	options, err := o.clientOptions()
	if err != nil {
		return nil, err
	}
	engine, err := client.New(options...)
	if err != nil {
		return nil, o.wrap(err)
	}
	// Append the path rather than resolving it as a URL reference, which could replace the authority or base path.
	req, err := http.NewRequestWithContext(ctx, method, engine.BaseURL()+path, body)
	if err != nil {
		return nil, rawRequestError{err: err}
	}
	req.Header.Set("Authorization", "Token "+o.Token)
	req.Header.Set("Accept-Encoding", "identity")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	httpClient := &http.Client{
		Transport:     o.transport(),
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, rawRequestError{err: err}
	}
	return res, nil
}

// net/http errors can include the full URL, including secret query values.
type rawRequestError struct{ err error }

func (e rawRequestError) Error() string {
	if errors.Is(e.err, context.DeadlineExceeded) {
		return "request to the Engine timed out"
	}
	if errors.Is(e.err, context.Canceled) {
		return "request to the Engine canceled"
	}
	return "request to the Engine failed"
}
func (e rawRequestError) Unwrap() error { return e.err }
