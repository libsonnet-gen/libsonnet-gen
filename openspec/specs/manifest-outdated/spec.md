# manifest-outdated Specification

## Purpose

`libsonnet-gen outdated` reports, read-only, which libraries are behind their upstream sources.

## Requirements

### Requirement: Read-only report
`libsonnet-gen outdated [name...]` SHALL list each selected library (every library when no name is given) with its current version, the newest available version and a status. It MUST NOT write the manifest, the lock or any library file.

#### Scenario: Nothing written
- **WHEN** `outdated` runs
- **THEN** no file in the project changes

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

### Requirement: Versions in GitHub URLs
For `crds`, `openapi` and `schema` URLs of files or release assets on GitHub (or of `doc.crds.dev`), the current version SHALL be the newest one in the refs of the URLs. The latest SHALL be the newest stable tag with the same prefix and as many numbers, else the newest such branch. A library whose URLs use several repositories or prefixes SHALL get one row for each, with a `source`.

#### Scenario: Release assets
- **WHEN** a library's newest URL is `https://github.com/o/r/releases/download/v1.19.1/crds.yaml` and `v1.20.0` is the newest stable tag
- **THEN** the row shows `1.19.1  1.20.0  outdated`

#### Scenario: Release branches
- **WHEN** a URL's ref is `release-1.35`, no tag starts with `release-` and the branch `release-1.36` exists
- **THEN** the latest version is `1.36`

### Requirement: Statuses
Each row SHALL have status `up-to-date`, `outdated`, `missing`, `not-updatable` (local files, and URLs without a version that can be looked up) or `error`. A listing failure SHALL mark only that library's row `error` and be logged on stderr.

#### Scenario: Registry down
- **WHEN** one library's registry is unreachable
- **THEN** its row has status `error` and the other rows are still reported

### Requirement: Output formats
The report SHALL be a table on stdout by default, and with `--json` an array of `{name, source, current, latest, status, error}` objects sorted by name. Logs SHALL stay on stderr.

#### Scenario: Machine-readable
- **WHEN** `outdated --json` runs
- **THEN** stdout is a single JSON array

### Requirement: Exit code
`outdated` SHALL exit 0 by default. With `--exit-code` it SHALL exit 1 when any row is `outdated`, `missing` or `error`.

#### Scenario: CI check
- **WHEN** `outdated --exit-code` runs and one library is outdated
- **THEN** the exit code is 1
