package anx

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// shortcut: these conservative limits are unmeasured; tune them once Engine rate data is available.
const (
	retryCount  = 3
	retryStart  = time.Second
	retryBudget = 10 * time.Second
)

type engineTransport struct {
	next http.RoundTripper
	opts Options
	now  func() time.Time
	wait func(context.Context, time.Duration) error
}

func (o Options) transport() engineTransport {
	return engineTransport{next: http.DefaultTransport, opts: o, now: time.Now, wait: waitForRetry}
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
		if err := t.wait(parent, delay); err != nil {
			return nil, err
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
		_, _ = fmt.Fprintf(t.opts.Notices, "%s %s %s %s\n", req.Method, debugURL(req.URL), label, t.now().Sub(start).Round(time.Millisecond))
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

func waitForRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	return context.Cause(ctx)
}

func debugURL(raw *url.URL) string {
	u := *raw
	u.User = nil
	u.Fragment = ""
	u.RawFragment = ""
	if u.RawQuery == "" {
		return u.String()
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		u.RawQuery = "REDACTED"
		return u.String()
	}
	for key, values := range query {
		lower := strings.ToLower(key)
		for _, sensitive := range []string{"token", "password", "secret", "signature", "key", "auth", "credential"} {
			if strings.Contains(lower, sensitive) {
				for i := range values {
					values[i] = "REDACTED"
				}
				break
			}
		}
	}
	u.RawQuery = query.Encode()
	return u.String()
}
