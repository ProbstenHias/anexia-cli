# Security policy

## Report a vulnerability

Do not open a public issue. [Report the vulnerability privately](https://github.com/ProbstenHias/anexia-cli/security/advisories/new) instead.

Include the affected version, the steps to reproduce the problem and its impact. Remove API tokens and other credentials from any output you attach.

## Supported versions

Only the [latest release](https://github.com/ProbstenHias/anexia-cli/releases/latest) receives security fixes.

## Verify release downloads

For releases after v0.10.0, verify a downloaded archive, Linux package, or `checksums.txt` with the GitHub CLI. Replace `<file>` with the path to your download:

```sh
gh attestation verify <file> --repo ProbstenHias/anexia-cli
```

The attestation verifies build provenance. macOS binaries are not notarized.
