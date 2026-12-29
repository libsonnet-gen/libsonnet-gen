# manifest-update Specification

## Purpose

`libsonnet-gen update` moves the versions pinned in the manifest to newer upstream releases. Re-resolving floating versions (discovered versions, charts without a `version`) is `install --refresh`.

## Requirements

### Requirement: Bump pinned versions
`libsonnet-gen update [name...]` SHALL rewrite pinned manifest versions (`helm.version` and `discover.versions`) for selected libraries to the newest version matching `includeVersions` (default: stable releases), then regenerate them. It SHALL report each change as `<name>: <old> -> <new>`.

#### Scenario: Pinned discover versions
- **WHEN** a manifest entry pins `"discover": {"versions": ["1.19.1"], ...}` and `1.20.0` is newest
- **THEN** `update` rewrites `discover.versions` to `["1.20.0"]` and regenerates

### Requirement: Standalone config selection
With `--config <file>` (repeatable, globs allowed), `update` SHALL edit standalone library files instead of the manifest. It SHALL reject unmatched patterns, positional names, and combination with `--manifest`.

#### Scenario: Update one package
- **WHEN** `update --config 'libs/cert-manager/cert-manager.libsonnet-gen.json'` runs without a manifest
- **THEN** only the selected library is updated

### Requirement: Patch and new-series targets
Each target SHALL move to the newest patch in its major/minor series. A newer minor or major SHALL add a target before existing targets while retaining them, including one for every equally current variant.

#### Scenario: Patch and minor releases
- **WHEN** targets `1.19.1` and `1.18.3` have upstream `1.19.2`, `1.18.4` and `1.20.0`
- **THEN** the targets become `1.20.0`, `1.19.2` and `1.18.4`

#### Scenario: Standard and experimental variants
- **WHEN** standard and experimental targets share the current version and a new minor exists
- **THEN** both variants gain a target for that minor

### Requirement: Output and ref preservation
Version changes SHALL preserve output-directory decorations and each selected upstream ref's exact spelling. Added targets SHALL retain their variant's prefixes and suffixes.

#### Scenario: Decorated outputs
- **WHEN** `provider-aws/0.36.1` moves to upstream tag `0.37.0` and `1.5.1-experimental` moves to `1.6.0`
- **THEN** the outputs become `provider-aws/0.37.0` and `1.6.0-experimental`, and URLs use the exact upstream tag spellings

### Requirement: Multi-source targets
All sources in a multi-source target SHALL receive compatible updates. When no source version maps to the output version, a new series SHALL produce a manual-output warning rather than an invented target version.

#### Scenario: Umbrella output
- **WHEN** a target output `2.6.4` has component versions that do not equal it and a component has a new minor
- **THEN** component sources update safely and the command warns that the new series needs manual output selection

### Requirement: Format-preserving edits
Standalone config edits SHALL preserve unrelated keys, values, array forms, indentation, and line endings. A successful update SHALL regenerate changed outputs before reporting success.

#### Scenario: Focused diff
- **WHEN** only one target changes
- **THEN** unrelated config content remains byte-for-byte unchanged

### Requirement: Standalone update atomicity
A failed standalone update SHALL restore the previous config and lock while other selected libraries continue. The command SHALL report every failed library.

#### Scenario: Missing new source
- **WHEN** a newly discovered target's source URL does not exist
- **THEN** that library's config and lock remain unchanged and other libraries still update

### Requirement: Upstream source inventory
Standalone updates SHALL validate configured sources through generation and warn about unlisted release assets or same-directory JSON/YAML files. Inventory failures SHALL NOT block an otherwise valid update.

#### Scenario: New release asset
- **WHEN** a release contains `cert-manager.yaml` but the config lists only `cert-manager.crds.yaml`
- **THEN** the update succeeds and logs the unlisted asset as a warning

### Requirement: Floating versions are install --refresh
`update` SHALL NOT re-resolve floating versions. A library with nothing pinned in the manifest SHALL be reported as `nothing pinned; use install --refresh` and MUST NOT make the command fail.

#### Scenario: Chart without a version
- **WHEN** `redis` has no `version` and `update redis` runs
- **THEN** the manifest and lock are unchanged and `redis` is reported with a hint to run `libsonnet-gen install --refresh redis`

### Requirement: Libraries that cannot be updated
Libraries whose versions cannot be listed (static URLs, local files) SHALL be reported as not updatable and MUST NOT make the command fail.

#### Scenario: Static schema URL
- **WHEN** a `jsonschema` entry points at a fixed URL
- **THEN** `update` reports it as not updatable and exits 0 if nothing else failed

### Requirement: Unknown names
If any selected name is not in the manifest, `update` MUST fail before changing anything, naming the unknown libraries.

#### Scenario: Typo
- **WHEN** `update k9s` runs and there is no `k9s`
- **THEN** the command fails naming `k9s`

### Requirement: Failures are isolated
A library that fails to update SHALL keep its previous manifest values, lock entry and files, and the other libraries SHALL still be updated. The command SHALL then fail listing every failed library.

#### Scenario: One repository down
- **WHEN** one of two libraries' repositories is unreachable
- **THEN** the other library is updated and the command fails naming the unreachable one

### Requirement: Standalone discover updates
With `--config`, `update` SHALL handle `discover` configs: if `discover.versions` is set, it bumps it to the newest matching version and refreshes the lock; if floating, it checks `outdated` against the sibling `libsonnet-gen.lock`, refreshes the lock, and regenerates without editing the config. Failures SHALL restore the previous config and lock.

#### Scenario: Floating discover upgrade
- **WHEN** `update --config` runs on a floating `discover` library behind upstream
- **THEN** it updates `libsonnet-gen.lock`, regenerates the new version, prunes removed versions, and leaves the config file unchanged
