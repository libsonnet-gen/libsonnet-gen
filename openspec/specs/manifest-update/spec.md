# manifest-update Specification

## Purpose

`libsonnet-gen update` moves the versions pinned in the manifest to newer upstream releases. Re-resolving floating versions (discovered versions, charts without a `version`) is `install --refresh`.

## Requirements

### Requirement: Bump pinned versions
`libsonnet-gen update [name...]` SHALL rewrite the versions pinned in the manifest for the selected libraries, or every library when no name is given (`helm.version` in shorthand entries or targets, and `specGenerator.versions`), to the newest version that matches `includeVersions` (default: stable releases), then regenerate them. It SHALL report each change as `<name>: <old> -> <new>`.

#### Scenario: Pinned chart
- **WHEN** an entry pins `"version": "20.1.0"` and `20.2.0` is the newest stable release
- **THEN** `update redis` changes the manifest to `20.2.0`, regenerates, and reports `redis: 20.1.0 -> 20.2.0`

#### Scenario: Others untouched
- **WHEN** `update redis` runs and `k8s` also pins an older version
- **THEN** `k8s` keeps its manifest values, lock entry and files

### Requirement: Standalone library files
With `--config <file>` (repeatable, globs allowed), `update` SHALL edit `<name>.libsonnet-gen.json` files instead of the manifest. For versioned GitHub and `doc.crds.dev` URLs, each target SHALL move to the newest patch in its major/minor series. When the newest current target has a newer minor or major release, `update` SHALL prepend a new target and retain existing targets. Unrelated JSON formatting SHALL remain unchanged.

#### Scenario: Patch and minor releases
- **WHEN** a config has targets `1.19.1` and `1.18.3`, and upstream offers `1.19.2`, `1.18.4` and `1.20.0`
- **THEN** the targets become `1.20.0`, `1.19.2` and `1.18.4`

### Requirement: Standalone update atomicity
A successful standalone update SHALL regenerate the library and write `libsonnet-gen.lock` beside its config. A failed update SHALL restore the previous config and lock while other selected libraries continue.

#### Scenario: Missing source at the new version
- **WHEN** a newly discovered target's source URL does not exist
- **THEN** that library's config and lock remain unchanged and the command reports the failure

### Requirement: Upstream source inventory
Standalone updates SHALL validate configured sources by generating from them. They SHALL warn when a release has unlisted JSON/YAML assets or when the same directory of a raw GitHub ref has unlisted JSON/YAML files. Failure to list this additional inventory SHALL be logged as a warning without blocking an otherwise valid update.

#### Scenario: New release asset
- **WHEN** the new upstream release contains `cert-manager.yaml` but the config lists only `cert-manager.crds.yaml`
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
