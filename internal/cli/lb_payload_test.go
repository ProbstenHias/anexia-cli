package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLBChildPayloads(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tt := range []struct {
		noun, endpoint, parent, field, value string
		flags                                []string
	}{
		{"backend", "backend", "load-balancer", "mode", "tcp", []string{"--mode=tcp"}},
		{"server", "server", "backend", "ip", "192.0.2.1", []string{"--address=192.0.2.1", "--port=80"}},
		{"frontend", "frontend", "load-balancer", "mode", "tcp", []string{"--mode=tcp"}},
		{"bind", "bind", "frontend", "address", "192.0.2.1", []string{"--address=192.0.2.1", "--port=80", "--tls=false"}},
		{"acl", "ACL", "backend", "criterion", "src", []string{"--criterion=src", "--value=192.0.2.1", "--index=0"}},
		{"rule", "rule", "frontend", "action", "deny", []string{"--type=connection", "--action=deny", "--index=0"}},
	} {
		t.Run(tt.noun, func(t *testing.T) {
			isolate(t)
			parent := tt.parent
			if parent == "load-balancer" {
				parent = "load_balancer"
			}
			base := "/api/LBaaS/v1/" + tt.endpoint + ".json"
			writes := make(chan string, 2)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				obj := map[string]any{"identifier": id, "name": "old", tt.field: tt.value, parent: map[string]string{"identifier": id}}
				if tt.noun == "bind" {
					obj["ssl"] = true
				}
				if r.Method != http.MethodGet {
					var body map[string]any
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, "new", body["name"])
					assert.Equal(t, tt.value, body[tt.field])
					assert.Equal(t, id, body[parent])
					if tt.noun == "bind" {
						assert.Equal(t, false, body["ssl"])
					}
					if tt.noun == "acl" || tt.noun == "rule" {
						assert.Equal(t, float64(0), body["index"])
					}
					writes <- r.Method + " " + r.URL.Path
				} else {
					assert.Equal(t, base+"/"+id, r.URL.Path)
				}
				assert.NoError(t, json.NewEncoder(w).Encode(obj))
			}))
			defer srv.Close()
			args := []string{"lb", tt.noun, "--api-base-url", srv.URL, "--token", "test-token"}
			_, _, err := run(t, append(append(args, "create", "--name=new", "--"+tt.parent+"="+id), tt.flags...)...)
			require.NoError(t, err)
			require.Len(t, writes, 1)
			require.Equal(t, "POST "+base, <-writes)
			update := append(slices.Clone(args), "update", id, "--name=new")
			switch tt.noun {
			case "bind":
				update = append(update, "--tls=false")
			case "acl", "rule":
				update = append(update, "--index=0")
			}
			_, _, err = run(t, update...)
			require.NoError(t, err)
			require.Len(t, writes, 1)
			require.Equal(t, "PUT "+base+"/"+id, <-writes)
			_, _, err = run(t, append(args, "update", id, "--name=")...)
			require.ErrorContains(t, err, "invalid usage")
			require.Empty(t, writes)
		})
	}
}
