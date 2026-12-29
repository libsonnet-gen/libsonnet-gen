# Spec Delta

## MODIFIED Requirements

### Requirement: Library files
With `--config <file>` (repeatable, globs allowed), `outdated` SHALL check `<name>.libsonnet-gen.json` files without needing a manifest, reading any sibling `libsonnet-gen.lock`. It SHALL fail when a pattern matches no file, a file is invalid, or combined with `--manifest` or library names.

#### Scenario: Discover library with sibling lock
- **WHEN** `outdated --config` checks a `discover` config whose sibling lock records `v1.1.0` and upstream has `v1.2.0`
- **THEN** the row reports `current: "v1.1.0"`, `latest: "v1.2.0"`, and `status: "missing"`

### Requirement: Current and latest versions
The current version SHALL come from the lock, else from the pinned config value. The latest version SHALL come from upstream (GitHub tags, GitHub releases for `discover.assets`, or Helm chart versions) matching `includeVersions`. For `discover` blocks, newer ungenerated versions SHALL have status `missing`.

#### Scenario: Behind upstream
- **WHEN** the lock pins `redis` at `20.1.0` and `20.2.0` is the newest stable release
- **THEN** the row shows `redis  20.1.0  20.2.0  outdated`
