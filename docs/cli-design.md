# CLI design

The contract for how `anexia` commands look and behave. The CLI follows what users want to do,
not how the Engine API is organized. `internal/cli/conformance_test.go` enforces the general rules.

## Commands

```
anexia <noun> <verb> [<name-or-id>] [flags]
anexia <group> <noun> <verb> [<name-or-id>] [flags]
```

| Command | Contents |
| --- | --- |
| `login`, `logout`, `whoami`, `account`, `config`, `version`, `completion` | local setup |
| `api <method> <path>` | raw Engine requests; `--input <file&#124;->` supplies a body |
| `location` | `list`, `get`; `get` also shows availability zones and disk types |
| `vm` | `list`, `get`, `create`, `update`, `delete`, `start`, `stop`, `restart`; `template`, `cpu-type`, `nic-type`, `free-ip`: what you choose from when creating one |
| `vlan`, `prefix`, `address` | CRUD; `address reserve` |
| `dns` | `zone` (CRUD, `import`, `apply`), `record` (CRUD) |
| `k8s` (alias `kubernetes`) | `cluster`, `node-pool`, `kubeconfig` |
| `lb` | `load-balancer`, `frontend`, `backend`, `server`, `bind`, `acl`, `rule`, `map`, `certificate`, `backend-switching-rule` |
| `storage` | `bucket`, `key`, `user`, `tenant`, `region`, `endpoint`, `backend`, `server-interface` |
| `function` | e5e functions; `function app` for applications |
| `api-gateway` | frontier: `api`, `endpoint`, `action`, `deployment` |
| `resource`, `tag`, `service` | the Engine's generic inventory; `resource tag list/add/remove` |
| `user`, `permission-group` | account administration |

Nouns are singular and accept their plural as an alias. A command exists only if a client library
supports the operation. A bare group or noun prints its help.

Verbs are `list`, `get`, `create`, `update`, `delete`. Other verbs are allowed where CRUD would
mislead, such as `start` or `reserve`. Never add `show`, `describe`, `ls`, `rm` or `edit`.

## Names and identifiers

Every argument or flag that refers to an object takes an identifier or a name. Locations also take
their code, such as `ANX04`.

- A 32-digit hex value is an identifier and is used without a lookup.
- Anything else must match exactly one object's whole name, code or identifier, ignoring case.
- No match is a not-found error. Several matches are a usage error that lists the candidates.
- `delete` shows both the name and the identifier in its prompt.

The Engine has separate core and vSphere location lists whose identifiers can differ. Each command
resolves a code against the list its endpoint expects.

## Flags

Global: `--config`, `--token`, `--account`, `--api-base-url`, `-o/--output`, `--no-headers`, `--query`, `--columns`, `-y/--yes`, `--debug`, `--timeout`.

`--timeout` limits each HTTP request, including reading its response body, not the whole command.
The usual default is 30s; a command can set a longer default.

- `list` returns every result. `--limit N` stops after N. Users never see Engine pages.
- Required flags are marked as required in help. Payload fields are flags on `create` and `update`.
- `update` sends only what the user changed, or reads first where the API needs the whole object.
  An update that changes nothing is a usage error.
- Durations are Go durations, sizes are GiB, enumerations are words. Never expose the API's numbers.
- `--wait` exists only on operations that finish later. It is bounded by `--wait-timeout`
  (default 15m), not by `--timeout`. Without it the message says "started", not "done".
- Secrets are read from stdin, a file or a hidden prompt, not only from a flag.

Kubernetes cluster creation requires `--api-server-allowlist`. Existing external
prefixes must be on a different VLAN from the internal IPv4 prefix.

## Output

- `api` streams successful responses to stdout unchanged, regardless of `--output`.
- Data goes to stdout. Prompts, notes and progress go to stderr.
- `table` and `tsv` show the columns people need, names before identifiers where both fit.
- `json` and `yaml` print the full API object with the API's field names.
- `--query` takes a jq expression with `-o json` or `-o yaml`. It uses the same field names as JSON, encodes one result directly, wraps multiple results in an array, and prints `null` for no result.
- `--columns` takes comma-separated column names with `-o table` or `-o tsv`. Names are case-insensitive and can contain spaces.
- Commands without selectable results reject both flags. Query compilation and column validation happen before any API call. If evaluation fails after a successful write, the CLI prints the full result and the error says the request succeeded.
- An empty list prints `[]` in structured formats and a note on stderr in tables.

## Safety and errors

- `delete`, and anything else that cannot be undone, asks first. `--yes` skips the question.
- `api` confirms POST, PUT, PATCH and DELETE because it cannot infer whether an endpoint is reversible.
  Use `--yes` when one of these requests reads its body from stdin.
- With no stdin to answer from, the command fails and names `--yes`.
- Errors read as `<what failed>: <why>`. Usage errors say how to fix the call.
- Error messages include the Engine reason when available, or the HTTP status if the error body stalls. A 401 suggests authenticating; a 403 reports missing permission.

| Code | Meaning |
| --- | --- |
| 0 | success |
| 1 | other failure |
| 2 | bad flags or arguments |
| 3 | missing or rejected token |
| 4 | not found |
| 5 | timeout |
| 6 | rate limited |
| 7 | confirmation declined |

## Client libraries

`github.com/anexia/go-anxsdk` is the default. Use `go.anx.io/go-anxcloud` for a resource when the
new SDK lacks an operation the CLI offers. Use one library per resource, not a mix.

The new SDK puts identifiers into URL paths unescaped, so validate and escape them first. Errors
from both libraries go through `internal/errmap`, so exit codes do not depend on the library.

When neither library has a usable call, call the endpoint directly and add it to
[Engine API](engine-api.md#endpoints-the-cli-calls-itself).

### Saved accounts

The top-level `token` and `api_base_url` still describe `default`. The optional
`accounts` mapping holds named entries with those same keys. `active_account`
selects the saved account and defaults to `default` when omitted. Names start
with a letter or digit and can also contain underscores and hyphens.

`config get` and `config set` address the saved active account for `token` and
`api_base_url` unless `--account` selects a different saved account.
`ANEXIA_ACCOUNT` and other credential overrides do not affect these commands. They also support
`active_account`. `config view` shows the whole file with all tokens masked;
`config path` is unchanged. Removing `default` clears its settings but leaves
the reserved default account available for future login.

`login` selects `--account`, then `ANEXIA_ACCOUNT`, then the active account.
`whoami` shows the identity for the resolved token. `logout` removes only the
saved token for `--account`, `ANEXIA_ACCOUNT`, or the active account, in that
order. It keeps the endpoint and account selection, and does not revoke the
token at the Engine.

`config get/set location` reads or writes the selected account's placement
location. Pass an empty value to clear it. Placement requires a location from
`--location`, `ANEXIA_LOCATION`, or the selected account, in that order. The
command reports a default it uses on stderr. List flags are not defaulted.

Login uses the OS keychain when available. A `token_keychain` marker replaces
`token` for that account. It identifies an entry by account name and a random marker.
A copied config shares that keychain entry, so logout in either copy removes it for both.
Older CLI versions reject configs containing `token_keychain`. Existing
plaintext tokens stay in the file until the next login. If the keychain is unavailable, login reports that it saved the token in the config file instead.
A timeout or other write failure leaves the previous config unchanged.
`config set token` always writes to the file. Local config inspection shows
`keychain` for a stored keychain token without reading it.

Shell completion never opens the keychain; remote suggestions require a flag, environment, or config-file token.
