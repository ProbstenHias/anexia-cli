// Package errmap translates errors into process exit codes and readable
// messages, so every command reports failures the same way.
package errmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"

	v1 "github.com/anexia/go-anxsdk/v1/common"
	v2 "github.com/anexia/go-anxsdk/v2/common"
	"go.anx.io/go-anxcloud/pkg/api"
	"go.anx.io/go-anxcloud/pkg/client"
)

// Exit codes the CLI reports. Scripts can branch on them without parsing
// messages.
const (
	// ExitOK signals success.
	ExitOK = 0
	// ExitError signals an unclassified failure.
	ExitError = 1
	// ExitUsage signals bad flags or arguments.
	ExitUsage = 2
	// ExitAuth signals a missing or rejected token.
	ExitAuth = 3
	// ExitNotFound signals that the requested object does not exist.
	ExitNotFound = 4
	// ExitTimeout signals that the request deadline elapsed.
	ExitTimeout = 5
	// ExitRateLimited signals that the Engine throttled the request.
	ExitRateLimited = 6
	// ExitCanceled signals that the user aborted a confirmation prompt.
	ExitCanceled = 7
)

// ErrUsage marks an error as caused by bad user input.
var ErrUsage = errors.New("invalid usage")

// ErrCanceled marks an operation the user declined to confirm.
var ErrCanceled = errors.New("canceled")

// ErrAuth marks a missing or rejected credential.
var ErrAuth = errors.New("not authenticated")

// ErrAuthAdvice marks an authentication failure with command-specific advice.
var ErrAuthAdvice = errors.New("authentication advice already provided")

// Usagef builds a usage error, which the CLI reports with ExitUsage.
func Usagef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUsage, fmt.Sprintf(format, args...))
}

// Usage marks an existing error as caused by bad user input. It is used for
// the flag and argument errors cobra produces, which carry a good message but
// no way to classify them.
func Usage(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%w: %w", ErrUsage, err)
}

// ExitCode classifies err into one of the documented exit codes.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, ErrCanceled):
		return ExitCanceled
	case errors.Is(err, ErrUsage):
		return ExitUsage
	case errors.Is(err, context.DeadlineExceeded):
		return ExitTimeout
	case isRateLimited(err):
		return ExitRateLimited
	case IsNotFound(err):
		return ExitNotFound
	case errors.Is(err, ErrAuth), errors.Is(err, api.ErrAccessDenied),
		hasStatus(err, http.StatusUnauthorized), hasStatus(err, http.StatusForbidden):
		return ExitAuth
	default:
		return ExitError
	}
}

// IsNotFound reports whether err is the Engine saying the thing is not there.
//
// The two go-anxcloud clients disagree on the shape: the generic one wraps
// api.ErrNotFound, the legacy one only carries the status. Callers that branch
// on not-found have to work on both, so they share this.
func IsNotFound(err error) bool {
	return errors.Is(err, api.ErrNotFound) || hasStatus(err, http.StatusNotFound)
}

// isRateLimited reports whether err was caused by Engine throttling.
// api.IsRateLimitError only type-switches on the error it is handed, so it
// misses the wrapped errors commands actually return.
func isRateLimited(err error) bool {
	if _, ok := errors.AsType[api.RateLimitError](err); ok {
		return true
	}

	return hasStatus(err, http.StatusTooManyRequests)
}

// IsTransient reports whether polling may repeat a failed read.
// Polling can continue after the HTTP transport exhausts its retries.
func IsTransient(err error) bool {
	var network *net.OpError
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) || isRateLimited(err) ||
		hasStatus(err, http.StatusInternalServerError) || hasStatus(err, http.StatusBadGateway) ||
		hasStatus(err, http.StatusServiceUnavailable) || hasStatus(err, http.StatusGatewayTimeout)
}

// hasStatus reports whether err carries the given HTTP status from the Engine.
//
// The two go-anxcloud clients report status differently: the generic one
// returns api.HTTPError, the legacy one returns *client.ResponseError. Both are
// checked so a command's exit code does not depend on which client it uses.
func hasStatus(err error, status int) bool {
	return hasStatusInTree(err, status, maxErrorDepth)
}

func hasStatusInTree(err error, status, depth int) bool {
	if err == nil || depth <= 0 {
		return false
	}

	switch e := err.(type) { //nolint:errorlint // every branch must be inspected, not only the first matching type
	case api.HTTPError:
		if e.StatusCode() == status {
			return true
		}
	case *client.ResponseError:
		if legacyStatus(e) == status {
			return true
		}
	case *v1.APIError:
		return e.StatusCode == status
	case *v2.APIError:
		return e.StatusCode == status
	}

	switch e := err.(type) { //nolint:errorlint // walking the tree needs the concrete unwrap shapes
	case interface{ Unwrap() []error }:
		for _, wrapped := range e.Unwrap() {
			if hasStatusInTree(wrapped, status, depth-1) {
				return true
			}
		}
	case interface{ Unwrap() error }:
		return hasStatusInTree(e.Unwrap(), status, depth-1)
	}

	return false
}

// legacyStatus reads the status off a legacy client error. It prefers the HTTP
// response, because the code in the decoded body is only present when the
// Engine chose to echo it there.
func legacyStatus(err *client.ResponseError) int {
	if err.Response != nil {
		return err.Response.StatusCode
	}

	return err.ErrorData.Code
}

// EngineReason adds a parsed Engine message without hiding the SDK status error.
type EngineReason struct {
	Cause      error
	Status     int
	Reason     string
	Validation map[string]string
}

func (e EngineReason) Error() string { return formatEngineMessage(e.Status, e.Reason, e.Validation) }
func (e EngineReason) Unwrap() error { return e.Cause }

// Message renders err for the user, adding a hint for the failures where the
// Engine's own wording is not actionable on its own. It classifies through
// ExitCode so a message and an exit code can never disagree.
func Message(err error) string {
	if err == nil {
		return ""
	}

	text := Detail(err)

	switch ExitCode(err) {
	case ExitAuth:
		if errors.Is(err, ErrAuthAdvice) {
			return text
		}
		if hasStatus(err, http.StatusForbidden) || errors.Is(err, api.ErrAccessDenied) {
			return text + " (the token lacks permission for this operation; --token and ANEXIA_TOKEN override the saved token)"
		}
		const overrides = "--token and ANEXIA_TOKEN override the saved token"
		if strings.Contains(text, "anexia login") {
			return text + " (" + overrides + ")"
		}
		return text + " (run 'anexia login'; " + overrides + ")"
	case ExitRateLimited:
		return text + " (retry later or lower the request rate)"
	default:
		return text
	}
}

// Detail returns the readable error without CLI advice. It replaces struct dumps with the message and
// status the Engine actually sent, keeping the calling command's prefix. Every
// dump in the chain is replaced: errors.As only finds the outermost, so a
// failure reported through more than one Engine call would otherwise still
// show Go struct formatting mid-sentence.
func Detail(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()

	for _, engineErr := range slices.Backward(responseErrors(err)) {
		text = replaceLast(text, engineErr.Error(), engineMessage(engineErr))
	}

	return text
}

func replaceLast(text, old, replacement string) string {
	before, after, ok := strings.CutLast(text, old)
	if !ok {
		return text
	}

	return before + replacement + after
}

// maxErrorDepth bounds the error tree walk, which joined errors make branch
// rather than recurse in a line. Nothing the CLI builds comes close, so this
// only exists so a pathological chain degrades the message instead of the
// process. It is not protection against a cyclic chain: the standard library's
// own errors.Is loops forever on one, so nothing downstream would survive it
// either.
const maxErrorDepth = 100

// responseErrors collects every legacy Engine error in the chain, outermost
// first. Joined errors branch, so the whole tree is walked rather than the
// single Unwrap chain errors.As follows.
func responseErrors(err error) []error {
	return collectResponseErrors(err, maxErrorDepth)
}

func collectResponseErrors(err error, depth int) []error {
	if err == nil || depth <= 0 {
		return nil
	}

	var found []error

	switch e := err.(type) { //nolint:errorlint // walking the tree needs the concrete shapes
	case interface{ Unwrap() []error }:
		for _, wrapped := range e.Unwrap() {
			found = append(found, collectResponseErrors(wrapped, depth-1)...)
		}
	case interface{ Unwrap() error }:
		found = collectResponseErrors(e.Unwrap(), depth-1)
	case *client.ResponseError, *v1.APIError, *v2.APIError:
		return []error{err}
	}

	return found
}

// engineMessage renders one legacy Engine error as the Engine's own wording
// plus its status, keeping any field-level validation detail: when the Engine
// rejects a field, naming it is the only actionable part of the message.
func engineMessage(err error) string {
	switch e := err.(type) { //nolint:errorlint // caller already selected the concrete errors
	case *client.ResponseError:
		return formatEngineMessage(legacyStatus(e), e.ErrorData.Message, e.ErrorData.Validation)
	case *v1.APIError:
		return sdkMessage(e.StatusCode, e.Body)
	case *v2.APIError:
		return sdkMessage(e.StatusCode, e.Body)
	default:
		return err.Error()
	}
}

func sdkMessage(status int, body string) string {
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return formatEngineMessage(status, jsonText([]byte(body)), nil)
	}
	message, fields := ParseEngineDetails(data)
	return formatEngineMessage(status, message, fields)
}

// ParseEngineDetails extracts displayable messages and validation fields from an Engine error object.
func ParseEngineDetails(data map[string]json.RawMessage) (string, map[string]string) {
	message := jsonText(data["message"])
	fields := make(map[string]string)
	readValidation(data, fields)
	var inner map[string]json.RawMessage
	if json.Unmarshal(data["error"], &inner) == nil {
		readValidation(inner, fields)
		if text := jsonText(inner["message"]); text != "" {
			message = text
		}
	} else if message == "" {
		message = jsonText(data["error"])
	}
	return message, fields
}

func readValidation(data map[string]json.RawMessage, fields map[string]string) {
	for _, key := range []string{"validation", "errors"} {
		var values map[string]json.RawMessage
		if json.Unmarshal(data[key], &values) == nil {
			for field, value := range values {
				if text := jsonText(value); text != "" {
					fields[field] = text
				}
			}
		}
	}
}

func jsonText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []string
	if json.Unmarshal(raw, &parts) == nil {
		return strings.Join(parts, "; ")
	}
	return ""
}

func formatEngineMessage(status int, message string, validation map[string]string) string {
	text := fmt.Sprintf("%s (%d)", message, status)
	if message == "" {
		text = fmt.Sprintf("the Engine returned status %d", status)
	}

	if len(validation) == 0 {
		return text
	}

	fields := make([]string, 0, len(validation))
	for field, reason := range validation {
		fields = append(fields, fmt.Sprintf("%s: %s", field, reason))
	}

	sort.Strings(fields)

	return fmt.Sprintf("%s (%s)", text, strings.Join(fields, ", "))
}
