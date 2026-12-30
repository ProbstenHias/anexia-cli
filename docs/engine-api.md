# Engine API

The CLI reaches the Anexia Engine through two Go libraries:

- [go-anxsdk](https://github.com/anexia/go-anxsdk), the default
- [go-anxcloud](https://github.com/anexia-it/go-anxcloud), for resources the default does not fully cover

[Client libraries](cli-design.md#client-libraries) explains which one to use.

## API documentation

The Engine documents its API per module. The pages load without a login, but they only list all
endpoints when you are signed in or send a token.

| Module | Explorer | Machine-readable |
| --- | --- | --- |
| Core: locations, users, resources, tags | [core](https://engine.anexia-it.com/api/core/doc/) | [Swagger 1.1](https://engine.anexia-it.com/api/core/resources.json) |
| Virtual machines | [vsphere](https://engine.anexia-it.com/api/vsphere/doc/) | [Swagger 1.1](https://engine.anexia-it.com/api/vsphere/resources.json) |
| VLANs | [vlan](https://engine.anexia-it.com/api/vlan/doc/) | [Swagger 1.1](https://engine.anexia-it.com/api/vlan/resources.json) |
| Prefixes and addresses | [ipam](https://engine.anexia-it.com/api/ipam/doc/) | [Swagger 1.1](https://engine.anexia-it.com/api/ipam/resources.json) |
| DNS | [clouddns](https://engine.anexia-it.com/api/clouddns/doc/) | [Swagger 1.1](https://engine.anexia-it.com/api/clouddns/resources.json) |
| Kubernetes | [kubernetes](https://engine.anexia-it.com/api/kubernetes/v2/doc) | [OpenAPI 3](https://engine.anexia-it.com/api/kubernetes/v2/openapi.json) |
| Object storage | [object_storage](https://engine.anexia-it.com/api/object_storage/v2/doc) | [OpenAPI 3](https://engine.anexia-it.com/api/object_storage/v2/openapi.json) |
| Storage server interfaces | | [OpenAPI 3](https://engine.anexia-it.com/api/dynamic_volume/v2/openapi.json) |

The `resources.json` files are an index. Each entry in `apis` points to the description of one resource.

## Endpoints the CLI calls itself

Some commands use an endpoint or parameter that the libraries lack or get wrong. Add new ones here.

| Endpoint | Used for | Why not the library | Code |
| --- | --- | --- | --- |
| `GET /api/core/v1/authentication/me.json` | `whoami` | neither library exposes the endpoint; the CLI omits credential fields from the response | [identity.go](../internal/anx/identity.go) |
| `GET /api/vsphere/v1/search/by_name.json`, `by_tags.json` | `vm list`, VM names | the go-anxcloud search cannot page and ignores 4xx errors | [vm_operations.go](../internal/cli/vm_operations.go) |
| `GET /api/vsphere/v1/powercontrol.json/{id}/tasks/{task}/info` | `vm start`, `stop` and `restart` with `--wait` | the CLI polls the task itself to apply its own timeouts and error handling | [vm_power.go](../internal/cli/vm_power.go) |
| `POST /api/kubernetes/v2/cluster/{id}/trigger/bump_kubernetes_minor_version` | `k8s cluster upgrade` | the client does not model the bodyless minor-version trigger | [k8s_cluster_upgrade.go](../internal/cli/k8s_cluster_upgrade.go) |
| `PATCH /api/kubernetes/v2/cluster/{id}`, `PATCH /api/kubernetes/v2/node_pool/{id}` | `k8s cluster update`, `k8s node-pool update` | update only supplied fields with v2 PATCH rather than the legacy full-object PUT | [k8s_update.go](../internal/cli/k8s_update.go) |
| `GET

The HTTP layer also corrects these library requests:

| Library request | Sent instead | Code |
| --- | --- | --- |
| `GET /api/core/v1/permissoingroup/permissions.json` (typo in go-anxsdk) | `/api/core/v1/permissiongroup/permissions.json` | [sdk.go](../internal/anx/sdk.go) |
| `GET /api/dynamic_volume/v2/storage_server_interfaces` | `/api/dynamic_volume/v1/storage_server_interfaces.json` | [storage_requests.go](../internal/anx/storage_requests.go) |
| `GET /api/object_storage/v2/...` | the same path with an `attributes` parameter, so the response has all fields | [storage_requests.go](../internal/anx/storage_requests.go) |

## Rate limits

The Engine can answer 429. It does not document its limits, and go-anxcloud
[notes](https://github.com/anexia-it/go-anxcloud/blob/v0.14.6/pkg/api/errors.go) that the response has
no `Retry-After` header yet.
