// Package command builds resource commands over SDK-independent functions.
package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/anexia/go-anxsdk/paging"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/api/types"
	"golang.org/x/term"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

// Page fetches one page of results, starting at page one.
type Page[T any] func(ctx context.Context, page, limit int) ([]T, error)

// ErrPageBackstop reports a listing that did not end within 1000 pages.
var ErrPageBackstop = errors.New("listing exceeded 1000 pages; narrow the filters or use --limit")

// Walk collects results until an empty page or the requested limit.
func Walk[T any](ctx context.Context, notices io.Writer, limit int, fetch Page[T]) ([]T, error) {
	return WalkPages(ctx, notices, limit, paging.EngineMaxPageLimit, fetch)
}

// WalkPages collects results with an endpoint-specific request size.
func WalkPages[T any](ctx context.Context, notices io.Writer, limit, size int, fetch Page[T]) ([]T, error) {
	if limit < 0 {
		return nil, errmap.Usagef("--limit must not be negative")
	}
	if size <= 0 {
		return nil, errmap.Usagef("page size must be positive")
	}
	maxPages := 1000
	truncated, completing := ctx.Value(completionLookup{}).(*int)
	if completing {
		maxPages = 10
		notices = io.Discard
	}
	file, ok := notices.(*os.File)
	interactive := ok && term.IsTerminal(int(file.Fd()))
	items := []T{}
	// Allow one extra request to confirm the end after exactly 1000 pages.
	for page := 1; page <= maxPages+1; page++ {
		if completing && page > maxPages {
			(*truncated)++
			return items, nil
		}
		if err := ctx.Err(); err != nil {
			if completing && errors.Is(err, context.DeadlineExceeded) {
				(*truncated)++
				return items, nil
			}
			return nil, err
		}
		if page > 1 && interactive && len(items) >= (page-1)*size {
			if _, err := fmt.Fprintf(notices, "loaded %d so far\n", len(items)); err != nil {
				return nil, err
			}
		}
		batch, err := fetch(ctx, page, size)
		if err != nil {
			if completing && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				(*truncated)++
				return items, nil
			}
			if page == 1 || !errmap.IsNotFound(err) {
				return nil, err
			}
			if _, err := fmt.Fprintf(notices, "warning: stopped at page %d, which the Engine reports does not exist; results may be missing\n", page); err != nil {
				return nil, err
			}
			return items, nil
		}
		if len(batch) == 0 {
			return items, nil
		}
		if page > maxPages {
			break
		}
		if limit > 0 && len(batch) >= limit-len(items) {
			return append(items, batch[:limit-len(items)]...), nil
		}
		items = append(items, batch...)
	}
	return nil, ErrPageBackstop
}

// SDKPage adapts a go-anxsdk page fetcher without relying on reported totals.
func SDKPage[T any](fetch paging.PageFetcher[T]) Page[T] {
	return func(ctx context.Context, page, limit int) ([]T, error) {
		res, err := fetch(ctx, paging.NewParams(page, limit))
		return res.Data, err
	}
}

// LegacyPage adapts the go-anxcloud generic List API.
func LegacyPage[T any](a api.API, filter types.FilterObject) Page[T] {
	return func(ctx context.Context, page, limit int) ([]T, error) {
		if hook, ok := filter.(types.PaginationSupportHook); ok && page > 1 {
			paged, err := hook.HasPagination(types.ContextWithOperation(ctx, types.OperationList))
			if err != nil || !paged {
				return nil, err
			}
		}
		var info types.PageInfo
		if err := a.List(ctx, filter, api.Paged(uint(page), uint(limit), &info)); err != nil {
			return nil, err
		}
		var items []T
		info.Next(&items)
		return items, info.Error()
	}
}
