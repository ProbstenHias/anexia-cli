package errmap_test

import (
	"fmt"
	"net/http"
	"testing"

	v1 "github.com/anexia/go-anxsdk/v1/common"
	v2 "github.com/anexia/go-anxsdk/v2/common"
	"github.com/stretchr/testify/assert"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestSDKError(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		err     error
		code    int
		message string
	}{
		{"v1 not found", &v1.APIError{StatusCode: http.StatusNotFound, Body: `{"error":{"message":"no VLAN"}}`}, errmap.ExitNotFound, "reading VLAN: no VLAN (404)"},
		{"v2 validation", &v2.APIError{StatusCode: http.StatusUnprocessableEntity, Body: `{"message":"invalid","errors":{"name":["required","unique"],"code":"unknown"}}`}, errmap.ExitError, "reading VLAN: invalid (422) (code: unknown, name: required; unique)"},
		{"v2 auth", &v2.APIError{StatusCode: http.StatusUnauthorized, Body: `{"error":"denied"}`}, errmap.ExitAuth, "reading VLAN: denied (401) (run 'anexia login'; --token and ANEXIA_TOKEN override the saved token)"},
		{"v1 rate limit", &v1.APIError{StatusCode: http.StatusTooManyRequests, Body: `<html>slow</html>`}, errmap.ExitRateLimited, "reading VLAN: the Engine returned status 429 (retry later or lower the request rate)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := fmt.Errorf("reading VLAN: %w", tt.err)
			assert.Equal(t, tt.code, errmap.ExitCode(err))
			assert.Equal(t, tt.message, errmap.Message(err))
		})
	}
}
