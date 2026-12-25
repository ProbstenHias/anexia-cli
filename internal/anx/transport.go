package anx

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// shortcut: these conservative limits are unmeasured; tune them once Engine rate data is available.
const (
	retryCount  = 2
	retryStart  = 100 * time.Millisecond
	retryBudget = 2 * time.Second
)

type engineTransport struct {
	next http.RoundTripper
	opts Options
	now  func() time.Time
}

func (o Options) transport() http.RoundTripper {
	return engineTransport{next: http.DefaultTransport, opts: o, now: time.Now}
}

func (t engineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	parent := req.Context()
	body := req.Body
	remaining := retryBudget
	for i := 0; ; i++ {
		res, err := t.attempt(req, body)
		if err != nil || res.StatusCode != http.StatusTooManyRequests || i == retryCount || (req.Body != nil && req.GetBody == nil) {
			return res, err
		}
		delay := retryDelay(res.Header.Get("Retry-After"), t.now(), retryStart<<i)
		if delay > remaining {
			return res, nil
		}
		remaining -= delay
		// Drain only a small fixed-length body so a streaming 429 cannot stall retries.
		if res.ContentLength > 0 && res.ContentLength <= 4096 {
			_, _ = io.Copy(io.Discard, res.Body)
		}
		_ = res.Body.Close()
		if t.opts.Notices != nil {
			_, _ = fmt.Fprintf(t.opts.Notices, "Engine rate limited (429), waiting %s before retrying\n", delay)
		}
		timer := time.NewTimer(delay)
		select {
		case <-parent.Done():
			timer.Stop()
			return nil, context.Cause(parent)
		case <-timer.C:
		}
		if err := parent.Err(); err != nil {
			return nil, context.Cause(parent)
		}
		if req.GetBody != nil {
			body, err = req.GetBody()
			if err != nil {
				return nil, fmt.Errorf("replaying request body: %w", err)
			}
		}
	}
}

func (t engineTransport) attempt(req *http.Request, body io.ReadCloser) (*http.Response, error) {
	ctx := req.Context()
	cancel := func() {}
	if t.opts.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, t.opts.Timeout)
	}
	attempt := req.Clone(ctx)
	attempt.Body = body
	version := t.opts.Version
	if version == "" {
		version = "dev"
	}
	attempt.Header.Set("User-Agent", "anexia-cli/"+version)
	start := t.now()
	res, err := t.next.RoundTrip(attempt)
	if t.opts.Debug && t.opts.Notices != nil {
		label := "error"
		if err == nil {
			label = strconv.Itoa(res.StatusCode)
		}
		u := *req.URL
		u.User = nil
		u.Fragment = ""
		u.RawFragment = ""
		// Redact all values, including malformed queries and unknown secret names.
		if u.RawQuery != "" {
			u.RawQuery = "REDACTED"
		}
		_, _ = fmt.Fprintf(t.opts.Notices, "%s %s %s %s\n", req.Method, u.String(), label, t.now().Sub(start))
	}
	if err != nil {
		cancel()
		return nil, err
	}
	res.Body = timedBody{ReadCloser: res.Body, cancel: cancel}
	return res, nil
}

type timedBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b timedBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}

func retryDelay(header string, now time.Time, fallback time.Duration) time.Duration {
	header = strings.TrimSpace(header)
	if seconds, err := strconv.ParseUint(header, 10, 64); err == nil {
		if seconds > uint64(retryBudget/time.Second) {
			return retryBudget + time.Second
		}
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(header); err == nil {
		return max(0, date.Sub(now))
	}
	return fallback
}
