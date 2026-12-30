package cli_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestK8sPatchReadFailureReportsAppliedUpdate(t *testing.T) {
	const id = "11111111111111111111111111111111"
	for _, args := range [][]string{{"cluster", "update", id}, {"node-pool", "update", id}, {"node-pool", "disk", "update", id, "--node-pool", id}} {
		t.Run(fmt.Sprint(args[:2]), func(t *testing.T) {
			isolate(t)
			patched := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodPatch:
					patched = true
					w.WriteHeader(http.StatusNoContent)
				case patched:
					assert.Equal(t, http.MethodGet, r.Method)
					w.WriteHeader(http.StatusForbidden)
				default:
					assert.Equal(t, http.MethodGet, r.Method)
					_, err := fmt.Fprintf(w, `{"identifier":%q,"nodepool":%q}`, id, id)
					assert.NoError(t, err)
				}
			}))
			t.Cleanup(srv.Close)
			_, _, err := run(t, append(append([]string{"k8s"}, args...), "--name", "changed", "--token", "tok", "--api-base-url", srv.URL)...)
			require.ErrorContains(t, err, "update was applied")
			require.ErrorContains(t, err, "reading it back failed")
		})
	}
}

func TestK8sUpgradeWaitFailureReportsStartedUpgrade(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	triggered := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost:
			triggered = true
			w.WriteHeader(http.StatusNoContent)
		case triggered:
			w.WriteHeader(http.StatusForbidden)
		default:
			_, err := fmt.Fprintf(w, `{"identifier":%q,"name":"demo","version":"1.34"}`, id)
			assert.NoError(t, err)
		}
	}))
	t.Cleanup(srv.Close)
	_, _, err := run(t, "k8s", "cluster", "upgrade", id, "--yes", "--wait", "--token", "tok", "--api-base-url", srv.URL)
	require.ErrorContains(t, err, `upgrade of cluster "demo" from Kubernetes 1.34 was started`)
	require.ErrorContains(t, err, "completion could not be confirmed")
}

func TestK8sKubeconfigPollRetriesRequestTimeout(t *testing.T) {
	isolate(t)
	const id = "11111111111111111111111111111111"
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		switch reads.Add(1) {
		case 1:
			_, err := fmt.Fprint(w, `{}`)
			assert.NoError(t, err)
		case 2:
			<-r.Context().Done()
		default:
			_, err := fmt.Fprint(w, `{"kubeconfig":"config"}`)
			assert.NoError(t, err)
		}
	}))
	t.Cleanup(srv.Close)
	stdout, _, err := run(t, "k8s", "kubeconfig", "get", id, "--timeout", "250ms", "--wait-timeout", "6s", "--token", "tok", "--api-base-url", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "config", stdout)
}
