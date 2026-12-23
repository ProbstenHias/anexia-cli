---
name: anexia-cli
description: Use when operating Anexia or Anexia Engine through the anexia command to manage locations, VMs, IP addresses, VLANs, prefixes, DNS, Kubernetes, load balancers, object storage, functions, API gateways, inventory, or accounts.
---

# Anexia CLI

## Discover commands

- Start with `anexia --help`. Read help for each group and verb before running it. Do not guess flags or infer commands from another cloud CLI.
- Where the command accepts a name or ID, names must match exactly, ignoring case. Locations also accept codes. If several objects match, use the intended object's ID; do not pick one by position.
- The Engine can change a name on creation: VMs get a customer number prefix, buckets get a suffix, and storage keys get a generated name. Continue with the name or ID from the create output.

## Read results

- Use `-o json` for structured data. Parse stdout only; prompts, notes, and progress go to stderr. Kubeconfig output is a credential document, not a JSON API object.
- Check the exit code before parsing or continuing: `0` success, `1` other failure, `2` usage, `3` authentication, `4` not found, `5` timeout, `6` rate limited, `7` confirmation declined.
- If help offers `--wait`, use it when the next step depends on completion. Without it, `started` does not mean complete. A timeout does not prove the Engine stopped the operation; check its state before retrying.

## Protect resources and secrets

- Never create, change, or delete anything the user did not ask for. Never pass `--yes` without the user's explicit confirmation of the action on that exact object.
- Never print or ask for the API token. If authentication is needed, have the user run `anexia login` themselves.
- Some secrets, such as a storage key's secret link, appear only on creation. Keep them out of chat and logs. Arrange a secure destination with the user before creating the key.
