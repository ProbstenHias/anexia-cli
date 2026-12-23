package anx

import (
	"net/http"

	"github.com/anexia/go-anxsdk"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/client"
)

// NewSDK builds a go-anxsdk client from resolved settings.
func NewSDK(opts Options) (*anxsdk.Client, error) {
	options, err := opts.clientOptions()
	if err != nil {
		return nil, err
	}
	legacy, err := client.New(options...)
	if err != nil {
		return nil, opts.wrap(err)
	}

	return anxsdk.NewClient(anxsdk.WithAPIKey(opts.Token), anxsdk.WithBaseURL(legacy.BaseURL()), anxsdk.WithHTTPClient(&http.Client{
		Transport:     redirectErrorTransport{next: http.DefaultTransport},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	})), nil
}

type redirectErrorTransport struct {
	next http.RoundTripper
}

func (t redirectErrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.next.RoundTrip(req)
	if err != nil || res.StatusCode < http.StatusMultipleChoices || res.StatusCode >= http.StatusBadRequest {
		return res, err
	}
	_ = res.Body.Close()
	return nil, api.NewHTTPError(res.StatusCode, req.Method, req.URL, nil)
}
