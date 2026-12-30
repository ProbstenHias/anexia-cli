package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"

	"github.com/stretchr/testify/require"
)

func TestLBEmptyParentAndMissingName(t *testing.T) {
	isolate(t)
	for _, verb := range []string{"get", "update", "delete"} {
		_, _, err := run(t, "lb", "backend", verb, "0123456789abcdef0123456789abcdef", "--load-balancer=")
		require.ErrorContains(t, err, "--load-balancer must not be empty")
	}
	for _, noun := range []string{"acl", "rule"} {
		_, _, err := run(t, "lb", noun, "create")
		require.ErrorContains(t, err, `required flag(s)`)
		require.ErrorContains(t, err, `"name"`)
	}
}

func TestLBRuleNamesRejectWhitespace(t *testing.T) {
	isolate(t)
	for _, noun := range []string{"acl", "rule"} {
		t.Run(noun, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("blank name sent in %s", r.Method)
					http.Error(w, "unexpected mutation", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(map[string]string{"identifier": lbTestID, "name": "office"}); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(srv.Close)
			base := []string{"lb", noun, "--name=  ", "--token=test-token", "--api-base-url", srv.URL}
			create := []string{"create", "--index=0", "--frontend=" + lbTestID}
			if noun == "acl" {
				create = append(create, "--criterion=src", "--value=192.0.2.0/24")
			} else {
				create = append(create, "--type=connection", "--action=deny")
			}
			for _, args := range [][]string{create, {"update", lbTestID}} {
				_, _, err := run(t, append(base, args...)...)
				require.ErrorIs(t, err, errmap.ErrUsage)
				require.ErrorContains(t, err, "--name must not be empty")
			}
		})
	}
}
