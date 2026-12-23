package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"go.anx.io/go-anxcloud/pkg/api/types"
)

// storageWrite uses the SDK for routing and the Engine schema for the write body.
type storageWrite struct {
	types.IdentifiedObject
	body   map[string]any
	result any
}

func (w *storageWrite) FilterAPIRequestBody(context.Context) (any, error) { return w.body, nil }
func (w *storageWrite) DecodeAPIResponse(_ context.Context, r io.Reader) error {
	return json.NewDecoder(r).Decode(w.result)
}

func (w *storageWrite) FilterAPIRequest(ctx context.Context, r *http.Request) (*http.Request, error) {
	op, err := types.OperationFromContext(ctx)
	if op == types.OperationUpdate {
		r.Method = http.MethodPatch
	}
	return r, err
}
