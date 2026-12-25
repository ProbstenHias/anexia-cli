# Contributing

Install Go 1.27, Git, and Make. Run `make help` from the checkout. Make runs the pinned lint and release tools through Go, so no separate installation is needed.

| Target | Use |
| --- | --- |
| `make help` | List targets. |
| `make build` | Build `bin/anexia` with version information. |
| `make install` | Install `anexia` into `GOBIN` or `GOPATH/bin`. |
| `make test` | Run tests with the race detector. |
| `make cover` | Run race tests, write `coverage.out` and `coverage.html`, and enforce 80% total coverage. |
| `make lint` | Check Go code and formatting. |
| `make fmt` | Format Go code. |
| `make docs` | Regenerate `docs/commands.md`. |
| `make tidy` | Update module metadata after dependency changes. |
| `make ci` | Run the lint and coverage checks used by CI. |
| `make clean` | Remove local build, coverage, and release output. |
| `make release-snapshot` | Build local release archives and Linux packages without publishing. |

Run `make ci` before opening a PR. Tests exercise the command tree against local HTTP test servers. Do not run live integration tests locally. See [AGENTS.md](AGENTS.md) for the command implementation pattern and API safety rules.

## Pull requests

Use a [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) title with a lowercase subject and no trailing period. The title becomes the commit subject on `main` when the PR is squash merged.

## Dependency updates

[Dependabot](.github/dependabot.yml) checks Go modules and GitHub Actions on Mondays. Minor and patch updates are grouped and [merge without review](.github/workflows/dependabot-auto-merge.yml) once the required checks pass. Major updates, the Anexia SDKs, and the release actions get separate PRs that need a manual merge. New versions wait seven days before Dependabot proposes them. The titles use `chore(deps):` and `ci(deps):`. If a bot title starts its subject with a capital letter, edit it before merging.

## Releases

release-please opens a release PR that updates `CHANGELOG.md` and `.release-please-manifest.json`. It reads the squash commit subjects: `feat:` bumps the minor version and `fix:` bumps the patch version. Merging the release PR creates the tag and GitHub release. GoReleaser builds and uploads archives and Linux packages, and updates the Homebrew cask and the [Scoop manifest](https://github.com/ProbstenHias/scoop-bucket) in the same workflow. Do not tag releases by hand. Use `make release-snapshot` to build the archives locally.
