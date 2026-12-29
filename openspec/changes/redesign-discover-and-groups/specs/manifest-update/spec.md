# Spec Delta

## ADDED Requirements

### Requirement: Standalone discover updates
With `--config`, `update` SHALL handle `discover` configs: if `discover.versions` is set, it bumps it to the newest matching version and refreshes the lock; if floating, it checks `outdated` against the sibling `libsonnet-gen.lock`, refreshes the lock, and regenerates without editing the config. Failures SHALL restore the previous config and lock.

#### Scenario: Floating discover upgrade
- **WHEN** `update --config` runs on a floating `discover` library behind upstream
- **THEN** it updates `libsonnet-gen.lock`, regenerates the new version, prunes removed versions, and leaves the config file unchanged

## MODIFIED Requirements

### Requirement: Bump pinned versions
`libsonnet-gen update [name...]` SHALL rewrite pinned manifest versions (`helm.version` and `discover.versions`) for selected libraries to the newest version matching `includeVersions` (default: stable releases), then regenerate them. It SHALL report each change as `<name>: <old> -> <new>`.

#### Scenario: Pinned discover versions
- **WHEN** a manifest entry pins `"discover": {"versions": ["1.19.1"], ...}` and `1.20.0` is newest
- **THEN** `update` rewrites `discover.versions` to `["1.20.0"]` and regenerates
