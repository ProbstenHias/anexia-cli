# Working on anexia

`anexia` is a Go CLI for the Anexia Engine. [CLI design](docs/cli-design.md) is the command contract. [CONTRIBUTING.md](CONTRIBUTING.md) covers setup and releases.

## Layout

- `cmd/anexia/main.go` starts the CLI. Keep commands in `internal/cli`, one file per area, with tests beside them.
- `internal/command` holds the shared command helpers. `internal/resource` is the old registry being phased out.
- `internal/anx` and `internal/config` handle API access and settings.
- `internal/output`, `internal/confirm`, and `internal/errmap` handle output, confirmation, and exit codes.

## Add a command

1. Read the contract and follow `internal/cli/location.go` and the VLAN commands in `internal/cli/network.go`. Use a singular noun with a plural alias and the standard verbs the client supports. A bare noun or group prints help.
2. Use `github.com/anexia/go-anxsdk` by default. If it lacks an operation the CLI offers for a resource, use `go.anx.io/go-anxcloud` for that whole resource. Do not mix clients for one resource. Validate and escape identifiers before passing them to the new SDK, and route both clients' errors through `internal/errmap`.
3. Use `command.List`, `Get`, `Create`, `Update`, and `Delete` for standard verbs. Use `Walk` for pagination, `Resolve` for name or ID lookup, and `PathID` for SDK path IDs. Use `Required` for required flags, `RequireChanges` for updates, `WaitFlags` and `Poll` for asynchronous operations, and `ReadInput` for file or stdin input. Keep update payloads limited to fields the user changed unless the API requires the whole object.
4. Exercise the real command tree with `net/http/httptest` and fake credentials. Cover the relevant success and error paths. The command-tree conformance tests check shared rules.

5. Use `command.CompleteIdentities` with the same listing used by `command.Resolve` for resource selectors.
6. Add at least one copyable `Example` to every `create` and `update` command, without real secrets.

## Checks and limits

- `make help` lists targets. Use `make test` for race tests, `make fmt` to format, and `make ci` for lint and coverage before handing off.
- Run `make docs` after changes to command help, arguments, or flags.
- Do not run live integration tests locally. Never call the real Anexia API or use the user's real token or config without explicit approval. Use `httptest` for API tests and never print tokens.
- Use Conventional Commits for commits and PR titles, for example `fix(vlan): reject ambiguous names`. Use a lowercase subject with no trailing period. The PR title becomes the squash commit subject and drives releases.
