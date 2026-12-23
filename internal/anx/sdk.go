package anx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/anexia/go-anxsdk"
	v1 "github.com/anexia/go-anxsdk/v1"
	"github.com/anexia/go-anxsdk/v1/ipam"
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
		Timeout:       opts.Timeout,
		Transport:     redirectErrorTransport{next: http.DefaultTransport},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	})), nil
}

type redirectErrorTransport struct {
	next http.RoundTripper
}

func (t redirectErrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Correct the go-anxsdk typo in the permission list endpoint.
	if req.Method == http.MethodGet && req.URL.Path == "/api/core/v1/permissoingroup/permissions.json" {
		req = req.Clone(req.Context())
		req.URL.Path = "/api/core/v1/permissiongroup/permissions.json"
		req.URL.RawPath = ""
	}
	if fields, ok := req.Context().Value(emptyUpdateFields{}).([]string); ok {
		var err error
		req, err = addEmptyFields(req, fields)
		if err != nil {
			return nil, err
		}
	}
	res, err := t.next.RoundTrip(req)
	if err != nil || res.StatusCode < http.StatusMultipleChoices || res.StatusCode >= http.StatusBadRequest {
		return res, err
	}
	_ = res.Body.Close()
	return nil, api.NewHTTPError(res.StatusCode, req.Method, req.URL, nil)
}

type emptyUpdateFields struct{}

// UpdateVLAN preserves an explicit empty description that the SDK's JSON v2 omitempty drops.
func UpdateVLAN(ctx context.Context, vlans v1.VlansAPI, id string, request v1.VlanUpdateRequest) (v1.VlanUpdateResponse, error) {
	if request.DescriptionCustomer != nil && *request.DescriptionCustomer == "" {
		ctx = context.WithValue(ctx, emptyUpdateFields{}, []string{"description_customer"})
	}
	return vlans.Update(ctx, id, request)
}

// UpdateAddress preserves explicit empty descriptions and reverse DNS names.
func UpdateAddress(ctx context.Context, addresses ipam.AddressAPI, id string, request ipam.AddressUpdateRequest) (ipam.AddressUpdateResponse, error) {
	var fields []string
	if request.DescriptionCustomer != nil && *request.DescriptionCustomer == "" {
		fields = append(fields, "description_customer")
	}
	if request.RdnsName != nil && *request.RdnsName == "" {
		fields = append(fields, "rdns_name")
	}
	if len(fields) > 0 {
		ctx = context.WithValue(ctx, emptyUpdateFields{}, fields)
	}
	return addresses.Update(ctx, id, request)
}

func addEmptyFields(req *http.Request, fields []string) (*http.Request, error) {
	defer func() { _ = req.Body.Close() }()
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decoding SDK update: %w", err)
	}
	for _, field := range fields {
		payload[field] = json.RawMessage(`""`)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encoding SDK update: %w", err)
	}
	updated := req.Clone(req.Context())
	updated.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	updated.Body = io.NopCloser(bytes.NewReader(body))
	updated.ContentLength = int64(len(body))
	return updated, nil
}
