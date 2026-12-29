# Proposal: Redesign `discover` and `groups`

## Why
Two configuration names created unnecessary friction before `v1.0.0`:
- `specGenerator` did not reflect that the block discovers upstream versions and targets, and GitHub discovery only supported CRD directories (`crdPath`), leaving release-asset repositories on manual `specs`.
- `prefix` required users to write escaped reversed-domain regular expressions (for example `^io\.cert-manager\..*`) instead of normal Kubernetes API group domains.
- Standalone `discover` library configs had no lock-backed replay or update flow in `generate --config`, `outdated --config`, or `update --config`.

## What changes
- **BREAKING:** Rename `specGenerator` to `discover` across configs, manifests, JSON Schema, CLI output, and docs, with no backwards-compatibility alias.
- Add `discover.assets` (string or list of asset file names supporting `{version}` and `{tag}` placeholders) for GitHub release-asset discovery, mutually exclusive with `crdPath`.
- **BREAKING:** Replace `prefix` and `--prefix` with `groups` (string or list of normal-order API group domains) and `--groups` (`--group`). Convert domains to reversed-domain regular expressions internally in the Kubernetes compiler.
- Migrate all 98 existing `libs/*/*.libsonnet-gen.json` configs from `prefix` to `groups`, adding `"groups": "services.k8s.aws"` to `aws-rds-controller`.
- Replay versions and URLs from sibling `libsonnet-gen.lock` files in `generate --config` and `outdated --config`, and update standalone `discover` configs (both pinned and floating) in `update --config`.
- Update `ansible/` inventory/publish logic for `discover` libraries and guard missing lockfiles in `scripts/open-library-updates.sh`.
- Update `README.md` (with table of contents), `AGENTS.md`, and changie notes.

## Out of scope
- Converting existing `libs/*` entries from manual `specs` to `discover` (handled in a follow-up pull request).
- Adding new libraries from the backlog.
- Archiving this change into `openspec/specs/` (done when cutting `v0.7.0`).
