package cli

import (
	"encoding/json"

	"go.anx.io/go-anxcloud/pkg/apis/common/gs"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type lbLoadBalancer struct{ lbv1.LoadBalancer }

func (o *lbLoadBalancer) UnmarshalJSON(data []byte) error {
	var body struct {
		*lbv1.LoadBalancer
		State gs.State `json:"state"`
	}
	body.LoadBalancer = &o.LoadBalancer
	if err := json.Unmarshal(data, &body); err != nil {
		return err
	}
	o.State.State = body.State
	return nil
}

type (
	lbACL  struct{ lbv1.ACL }
	lbRule struct{ lbv1.Rule }
)

func (o *lbACL) UnmarshalJSON(data []byte) error {
	return decodeLBIndex(data, &o.ACL)
}

func (o *lbRule) UnmarshalJSON(data []byte) error {
	return decodeLBIndex(data, &o.Rule)
}

func decodeLBIndex(data []byte, item any) error {
	// Decode the index separately: the Engine sends an empty string for an unset index.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if string(fields["index"]) == `""` {
		fields["index"] = json.RawMessage("null")
	}
	normalized, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return json.Unmarshal(normalized, item)
}

type lbResult[T any] struct {
	item  T
	state gs.State
}

func (r lbResult[T]) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(r.item)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	state, err := json.Marshal(r.state.Text)
	if err != nil {
		return nil, err
	}
	fields["state"] = state
	return json.Marshal(fields)
}

func lbDetailColumns[T any](columns []resource.Column[T]) []resource.Column[lbResult[T]] {
	cols := make([]resource.Column[lbResult[T]], 0, len(columns)+1)
	for _, c := range columns {
		cols = append(cols, resource.Column[lbResult[T]]{Name: c.Name, Value: func(r *lbResult[T]) string { return c.Value(&r.item) }})
	}
	return append(cols, resource.Column[lbResult[T]]{Name: "state", Value: func(r *lbResult[T]) string { return r.state.Text }})
}
