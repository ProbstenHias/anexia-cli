package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ProbstenHias/anexia-cli/internal/config"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func TestLogin(t *testing.T) {
	const token = "new-secret-token"
	for _, tt := range []struct {
		name     string
		status   int
		existing bool
	}{
		{"save verified token", http.StatusOK, false},
		{"retain stored base URL", http.StatusOK, true},
		{"do not create on rejection", http.StatusUnauthorized, false},
		{"do not overwrite on rejection", http.StatusUnauthorized, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := isolate(t)
			seen := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/core/v1/location.json" || r.URL.Query().Get("limit") != "1" || r.Header.Get("Authorization") != "Token "+token {
					t.Error("unexpected verification request")
				}
				select {
				case seen <- struct{}{}:
				default:
					t.Error("multiple verification requests")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				if tt.status == http.StatusOK {
					_, _ = io.WriteString(w, `{"data":{"data":[]}}`)
				} else {
					_, _ = io.WriteString(w, `{"message":"rejected `+token+`"}`)
				}
			}))
			defer srv.Close()
			args := []string{"login"}
			before := config.Config{Token: "previous-token", APIBaseURL: srv.URL}
			if tt.existing {
				require.NoError(t, config.Save(path, before))
			} else {
				args = append(args, "--api-base-url", srv.URL)
			}
			out, notes, err := runWithInput(t, token+"\n", args...)
			require.Len(t, seen, 1)
			require.NotContains(t, out+notes+errmap.Message(err), token)
			if tt.status == http.StatusOK {
				require.NoError(t, err)
				saved, loadErr := config.Load(path)
				require.NoError(t, loadErr)
				require.Equal(t, token, saved.Token)
				if tt.existing {
					require.Equal(t, before.APIBaseURL, saved.APIBaseURL)
				}
				return
			}
			require.Equal(t, errmap.ExitAuth, errmap.ExitCode(err))
			if tt.existing {
				saved, loadErr := config.Load(path)
				require.NoError(t, loadErr)
				require.Equal(t, before, saved)
			} else {
				_, statErr := os.Stat(path)
				require.ErrorIs(t, statErr, os.ErrNotExist)
			}
		})
	}
}
