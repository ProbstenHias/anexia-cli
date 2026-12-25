package anx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-logr/logr"
	"go.anx.io/go-anxcloud/pkg/client"
)

const identityPath = "/api/core/v1/authentication/me.json"

type IdentityGroup struct {
	Name       string `json:"name" yaml:"name"`
	Identifier string `json:"identifier" yaml:"identifier"`
}

// Identity omits API token and signature fields from the wire type entirely.
type Identity struct {
	Identifier             string          `json:"identifier" yaml:"identifier"`
	FirstName              string          `json:"first_name" yaml:"first_name"`
	LastName               string          `json:"last_name" yaml:"last_name"`
	Email                  string          `json:"email" yaml:"email"`
	OrganizationName       string          `json:"organization_name" yaml:"organization_name"`
	OrganizationIdentifier string          `json:"organization_identifier" yaml:"organization_identifier"`
	Active                 bool            `json:"active" yaml:"active"`
	Type                   string          `json:"type" yaml:"type"`
	PermissionGroups       []IdentityGroup `json:"permission_groups,omitempty" yaml:"permission_groups,omitempty"`
	LoginOrganizations     []IdentityGroup `json:"login_organizations,omitempty" yaml:"login_organizations,omitempty"`
}

// Whoami uses status-only error handling because even error bodies can carry credentials.
func Whoami(ctx context.Context, opts Options) (Identity, error) {
	options, err := opts.clientOptions()
	if err != nil {
		return Identity{}, err
	}
	c, err := client.New(append(options, client.WithClient(engineHTTPClient(true, opts.Timeout)))...)
	if err != nil {
		return Identity{}, opts.wrap(err)
	}
	// Override any context logger so SDK tracing cannot read the response body.
	req, err := http.NewRequestWithContext(logr.NewContext(ctx, logr.Discard()), http.MethodGet, strings.TrimRight(c.BaseURL(), "/")+identityPath, nil)
	if err != nil {
		return Identity{}, fmt.Errorf("building identity request: %w", err)
	}
	res, err := c.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("requesting identity: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	var identity *Identity
	if err := json.NewDecoder(res.Body).Decode(&identity); err != nil || identity == nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return Identity{}, err
		}
		return Identity{}, errors.New("decoding identity: invalid Engine response")
	}
	return *identity, nil
}
