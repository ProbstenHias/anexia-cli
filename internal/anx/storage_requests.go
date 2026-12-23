package anx

import (
	"net/http"
	"strings"
)

// storageRequests corrects legacy SDK GETs without changing writes or status handling.

type storageRequests struct{ next http.RoundTripper }

func (t storageRequests) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return t.next.RoundTrip(req)
	}
	const interfaceList = "/api/dynamic_volume/v2/storage_server_interfaces"
	if strings.HasSuffix(req.URL.Path, interfaceList) {
		rewritten := req.Clone(req.Context())
		rewritten.URL.Path = strings.TrimSuffix(req.URL.Path, interfaceList) + "/api/dynamic_volume/v1/storage_server_interfaces.json"
		rewritten.URL.RawPath = ""
		return t.next.RoundTrip(rewritten)
	}
	const storagePath = "/api/object_storage/v2/"
	_, suffix, ok := strings.Cut(req.URL.Path, storagePath)
	if !ok {
		return t.next.RoundTrip(req)
	}
	kind, _, detail := strings.Cut(suffix, "/")
	if detail && kind != "bucket" {
		return t.next.RoundTrip(req)
	}
	attributes := storageReadAttributes(kind)
	if attributes == "" {
		return t.next.RoundTrip(req)
	}
	rewritten := req.Clone(req.Context())
	query := rewritten.URL.Query()
	query.Set("attributes", attributes)
	rewritten.URL.RawQuery = query.Encode()
	return t.next.RoundTrip(rewritten)
}

func storageReadAttributes(kind string) string {
	const common = "identifier,name"
	switch kind {
	case "bucket":
		return common + ",state,backend,tenant,region,object_count,object_size,versioning_active,object_lock_lifetime,description"
	case "endpoint":
		return common
	case "region":
		return common + ",description,backend"
	case "key":
		return common + ",state,backend,tenant,user,expiry_date,description"
	case "tenant":
		return common + ",state,backend,remote_id,suffix,description,quota,usage,latest_sync"
	case "user":
		return common + ",user_name,state,full_name,enabled,backend,tenant"
	case "s3_backend":
		return common + ",latest_sync"
	default:
		return ""
	}
}
