# anexia-cli

`anexia` is a command-line client for the [Anexia Engine](https://engine.anexia-it.com/). Use it to inspect and manage VMs, networks, DNS, Kubernetes, object storage, and other Engine resources.

## Install

### Homebrew

```sh
brew install --cask ProbstenHias/tap/anexia
```

### Scoop

```powershell
scoop bucket add probstenhias https://github.com/ProbstenHias/scoop-bucket
scoop install probstenhias/anexia
```

### Linux packages

Download the `.deb`, `.rpm`, or `.apk` for your architecture from the [latest release](https://github.com/ProbstenHias/anexia-cli/releases/latest). Run the matching command as root in the download directory:

```sh
apt install ./anexia_*.deb                      # Debian, Ubuntu
dnf install ./anexia_*.rpm                      # Fedora, RHEL
apk add --allow-untrusted ./anexia_*.apk        # Alpine
```

The Homebrew cask and Linux packages install Bash, Zsh, and Fish completions and the `anexia(1)` man pages.
Press Tab to complete commands, flags, output formats, and resource names or IDs. Some choices use context you already typed, such as a location for VM templates or a zone for DNS records.
Live suggestions use your configured credentials and only read from the Engine. If the Engine is slow or unavailable, completion returns without an error.

The packages are not signed and do not update themselves. Install the newer file to upgrade.

### mise

```sh
mise use -g github:ProbstenHias/anexia-cli
```

mise skips very recent releases by default, so a new version can take a while to appear.

### Prebuilt archives

Download a [release archive](https://github.com/ProbstenHias/anexia-cli/releases) for macOS, Linux, or Windows on amd64 or arm64. Extract the `.tar.gz` or Windows `.zip` and put `anexia` (`anexia.exe` on Windows) on your `PATH`.

### Verify release downloads

For releases after v0.10.0, verify a downloaded archive, Linux package, or `checksums.txt` with the GitHub CLI. Replace `<file>` with the path to your download:

```sh
gh attestation verify <file> --repo ProbstenHias/anexia-cli
```

The attestation verifies build provenance. macOS binaries are not notarized.

### Go

With Go 1.27 or newer, run:

```sh
go install github.com/ProbstenHias/anexia-cli/cmd/anexia@latest
```

This puts `anexia` in `GOBIN`, or in `$(go env GOPATH)/bin` if `GOBIN` is not set. Make sure that directory is on your `PATH`.

### From source

Install Go 1.27 and Make. In a checkout of this repository, run:

```sh
make build
./bin/anexia --help
```

Put `bin/anexia` on your `PATH`, or run it directly.

## Sign in

```sh
anexia login
anexia location list --limit 5
```

The login prompt hides your API token. The CLI verifies it and saves it in your OS keychain. If the keychain is unavailable, login saves it in the config file with mode `0600` where supported. Login reports which storage it used.

## Common tasks

Examples use sample names. Replace them with values from your account. Where a command accepts a name or ID, names match the whole name, ignoring case. Use an ID if several objects share a name. Locations also accept codes such as `ANX04`.

### Find a location and manage a VM

```sh
anexia location get ANX04
anexia vm template list --location ANX04
anexia vm create --name web-01 --location ANX04 --template Debian --vlan web \
  --cpus 2 --memory 4 --disk 40 --ssh-key ~/.ssh/id_ed25519.pub --wait
anexia vm stop 12345-web-01 --wait
anexia vm delete 12345-web-01
```

The Engine puts your customer number in front of the VM name, so use the name that `vm create --wait` or `vm list` shows. Use a template and VLAN available at your location. Memory and disk sizes are in GiB. Delete asks for confirmation. When an operation offers `--wait`, use it to wait for completion. Without it, `started` means the Engine accepted the request, not that it finished. `--wait-timeout` bounds the wait; `--timeout` bounds each API request.

### Find an IP address and manage DNS records

```sh
anexia address list --prefix 192.0.2.0/24 --ip-version 4
anexia dns record list example.com --type A
anexia dns record create example.com www A 192.0.2.10 --ttl 3600
```

### Save a kubeconfig

In a POSIX shell, save the kubeconfig to a new file with restricted permissions:

```sh
(umask 077; set -C; anexia k8s kubeconfig get demo > demo.kubeconfig)
```

The command waits for the document if it is not ready. Treat the file as a credential.

### Create an object storage bucket

```sh
anexia storage bucket create --name backups --backend object-store --region eu --tenant team
```

Use the bucket name in the response. The Engine appends a suffix to the `--name` prefix.

## Output and scripts

```sh
anexia location list -o json --query 'map(.code)'
anexia location list -o tsv --columns code,name --no-headers
```

Output formats are `table` (default), `tsv`, `json`, and `yaml`. Use JSON for parsing. Data goes to stdout; prompts, progress, and errors go to stderr. `--no-headers` applies to tables and TSV.

Use `--query` with JSON or YAML to select API fields with [jq syntax](https://jqlang.org/manual/). Use `--columns` with tables or TSV to choose column names in order. Quote names that contain spaces, for example `--columns 'name,power state'`.

Use `api <method> <path>` for endpoints without a dedicated command. It uses the configured Engine and token, streams successful responses unchanged, and does not follow redirects. Use `--input <file|->` for a request body. POST, PUT, PATCH and DELETE ask for confirmation; use `--yes` when supplying their request body on stdin.

Check the exit code before using the output or starting the next step:

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Other failure |
| 2 | Invalid arguments or flags |
| 3 | Missing or rejected token |
| 4 | Not found |
| 5 | Timeout |
| 6 | Rate limited |
| 7 | Confirmation declined |

## Configuration

Use `anexia login --account work` to save credentials for an account. `login` selects `--account`, then `ANEXIA_ACCOUNT`, then the active account. Use `anexia account list` to see the active account and `anexia account use work` to switch. Use `--account work` for one invocation, or `ANEXIA_ACCOUNT` to select an account in the environment. `anexia account remove work` asks for confirmation and switches back to `default` if `work` was active.

Credentials are selected in this order: `--token`, `--account`, `ANEXIA_TOKEN`, `ANEXIA_ACCOUNT`, the saved active account, then `default`. `--token` and `--account` may be combined only for login. An explicit token uses the legacy default endpoint unless `--api-base-url` or `ANEXIA_API_BASE_URL` overrides it. Empty environment values are ignored. Prefer login to passing a token on the command line.

Use `anexia whoami` to check the identity of the current token. `anexia logout` removes the saved token without revoking it at the Engine.

Set a placement default with `anexia config set location <value>`. `ANEXIA_LOCATION` overrides the saved value and `--location` overrides both. Defaults never filter lists.

Run `anexia config path` to see the file path. The CLI checks `--config`, then `ANEXIA_CONFIG`, then `$XDG_CONFIG_HOME/anexia/config.yaml`, then `~/.config/anexia/config.yaml`.

## Command overview

Use `anexia --help` for the top-level commands, or `anexia vm --help` for a specific area. A bare group or noun shows help. Resource commands use a singular noun and a verb, with an optional group, as in `vm list` or `dns record list`. Nouns also accept plural aliases.

See the [command reference](docs/commands.md) for every command, argument, and flag.

| Area | Commands |
| --- | --- |
| Compute | `location`, `vm`, `k8s`, `function` |
| Networking | `vlan`, `prefix`, `address`, `dns`, `lb`, `api-gateway` |
| Storage | `storage` |
| Inventory and accounts | `resource`, `tag`, `service`, `user`, `permission-group` |
| Local setup | `login`, `config`, `completion`, `version` |

### Kubernetes clusters

Cluster creation requires the API server CIDR allowlist. Replace the example CIDR with the network that needs access.

```sh
anexia k8s cluster create --name storefront --location ANX04 --api-server-allowlist 192.0.2.0/24
```

## Use with coding agents

Install the [Anexia CLI skill](skills/anexia-cli/SKILL.md) in your agent project after installing `anexia`:

```sh
npx skills add ProbstenHias/anexia-cli
```

The skill does not install the CLI or sign you in.

The CLI uses Anexia's Go libraries, [go-anxsdk](https://github.com/anexia/go-anxsdk) and [go-anxcloud](https://github.com/anexia-it/go-anxcloud). [Engine API](docs/engine-api.md) links the API documentation and lists the endpoints the CLI calls directly.

See [CONTRIBUTING.md](CONTRIBUTING.md) to work on the project. [MIT license](LICENSE).
