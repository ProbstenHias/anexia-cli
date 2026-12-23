package anx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anexia/go-anxsdk/paging"
	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/anexia/go-anxsdk/v1/core"
	"github.com/stretchr/testify/require"
	"go.anx.io/go-anxcloud/pkg/api"

	"github.com/ProbstenHias/anexia-cli/internal/anx"
)

func TestSDKHTTP(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		status int
		body   string
	}{
		{"redirect", http.StatusFound, `{"error":"log in"}`},
		{"validation", http.StatusUnprocessableEntity, `{"error":{"validation":{"name":"required"}}}`},
		{"server failure", http.StatusBadGateway, `{"message":"gateway failed"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/login" {
					t.Error("followed redirect")
				}
				if r.Header.Get("Authorization") != "Token test-token" {
					t.Error("missing authorization header")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Location", "/login")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c, err := anx.NewSDK(anx.Options{Token: "test-token", BaseURL: srv.URL})
			require.NoError(t, err)
			_, err = c.V1().Core().Locations().List(t.Context(), paging.NewParams(1, 1), core.LocationListParams{})
			if tt.status < 400 {
				var redirect api.HTTPError
				require.ErrorAs(t, err, &redirect)
				require.Equal(t, tt.status, redirect.StatusCode())
				return
			}
			var apiErr *common.APIError
			require.ErrorAs(t, err, &apiErr)
			require.Equal(t, tt.status, apiErr.StatusCode)
			require.Equal(t, tt.body, apiErr.Body)
		})
	}
	_, err := anx.NewSDK(anx.Options{})
	require.ErrorIs(t, err, anx.ErrNoToken)
	_, err = anx.NewSDK(anx.Options{Token: "test-token", BaseURL: "invalid"})
	require.ErrorContains(t, err, "invalid base URL")
}
