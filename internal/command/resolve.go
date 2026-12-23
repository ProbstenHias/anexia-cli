package command

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"

	"github.com/anexia/go-anxsdk"
	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"go.anx.io/go-anxcloud/pkg/api"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

type Identity struct {
	ID, Name, Code string
}

func (i Identity) String() string { return fmt.Sprintf("%q (%s)", i.Name, i.ID) }

func Resolve(ctx context.Context, noun, input string, list func(context.Context) ([]Identity, error)) (string, error) {
	if common.IsEngineIdentifier(input) {
		return input, nil
	}
	if strings.TrimSpace(input) == "" {
		return "", errmap.Usagef("specify a %s name or identifier", noun)
	}
	items, err := list(ctx)
	if err != nil {
		return "", err
	}
	var matches []string
	var id string
	for _, item := range items {
		if strings.EqualFold(input, item.Name) || strings.EqualFold(input, item.Code) || strings.EqualFold(input, item.ID) {
			matches = append(matches, item.String())
			id = item.ID
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%s %q: %w", noun, input, api.ErrNotFound)
	case 1:
		return id, nil
	default:
		return "", errmap.Usagef("%s %q matches %s; use an identifier", noun, input, strings.Join(matches, ", "))
	}
}

func CoreLocation(ctx context.Context, notices io.Writer, sdk *anxsdk.Client, input string) (string, error) {
	return Resolve(ctx, "location", input, func(ctx context.Context) ([]Identity, error) {
		items, err := Walk(ctx, notices, 0, SDKPage(sdk.V1().Core().Locations().ListPageFetcher(core.LocationListParams{})))
		matches := make([]Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, Identity{ID: item.Identifier, Name: item.Name, Code: item.Code})
		}
		return matches, err
	})
}

func VSphereLocation(ctx context.Context, notices io.Writer, sdk *anxsdk.Client, input string) (string, error) {
	return Resolve(ctx, "vSphere location", input, func(ctx context.Context) ([]Identity, error) {
		items, err := Walk(ctx, notices, 0, SDKPage(sdk.V1().VSphere().Provisioning().ListLocationPageFetcher()))
		matches := make([]Identity, 0, len(items))
		for _, item := range items {
			matches = append(matches, Identity{ID: item.ID, Name: item.Name, Code: item.Code})
		}
		return matches, err
	})
}

func PathID(noun, id string) (string, error) {
	switch strings.TrimSpace(id) {
	case "", ".", "..":
		return "", errmap.Usagef("invalid %s identifier %q", noun, id)
	}
	if strings.ContainsAny(id, `/\`) || strings.ContainsFunc(id, unicode.IsControl) {
		return "", errmap.Usagef("invalid %s identifier %q", noun, id)
	}
	return url.PathEscape(id), nil
}
