# Spec Delta

## ADDED Requirements

### Requirement: specs or discover
A library config SHALL set either `specs` or `discover`, never both. Setting `specGenerator` SHALL be rejected as an unknown field.

#### Scenario: Legacy field rejected
- **WHEN** a config contains `specGenerator`
- **THEN** validation fails with `unknown field "specGenerator"`

### Requirement: discover settings
`discover` SHALL accept `type` (`github` or `helm`), `versionLimit` (default 10), `versions`, `includeVersions`, and source-specific settings. `versionLimit` and `versions` SHALL be mutually exclusive.

#### Scenario: Mutually exclusive limits
- **WHEN** `discover` sets both `versionLimit` and `versions`
- **THEN** validation fails reporting them as mutually exclusive

### Requirement: GitHub discovery settings
For `type: "github"`, `discover` SHALL require `repo` and library-level `groups`, and SHALL accept either `crdPath` or `assets`, never both. Asset names SHALL be file names without `/`.

#### Scenario: Asset with path separator
- **WHEN** `discover.assets` contains `dir/crds.yaml`
- **THEN** validation fails stating asset names must be file names, not paths

### Requirement: Helm discovery settings
For `type: "helm"`, `discover` SHALL require `chart` and SHALL require `repo` unless `chart` starts with `oci://`. `repo`, `schemaMode`, and `auth` follow the Helm target rules, so `repo` MUST NOT start with `oci://`.

#### Scenario: OCI chart without repo
- **WHEN** a `helm` `discover` block sets `"chart": "oci://ghcr.io/x/charts/app"` and omits `repo`
- **THEN** validation passes

## MODIFIED Requirements

### Requirement: Library-level filters
Kubernetes configs SHALL filter definitions with `groups` (a domain string or list in normal domain order) at the library level, overridable per target. OpenAPI configs SHALL use `include` (library or target, target wins) as a Go regular expression. Setting `prefix` SHALL be rejected as an unknown field.

#### Scenario: Regex rejected
- **WHEN** `groups` is set to `^io\.x\..*`
- **THEN** validation fails stating it must be a domain name

#### Scenario: Target override
- **WHEN** the library sets `"groups": "a.io"` and one target sets `"groups": "b.io"`
- **THEN** that target filters by `b.io` and the others by `a.io`

## REMOVED Requirements

### Requirement: specs or specGenerator
**Reason**: Renamed `specGenerator` to `discover` before `v1.0.0`.
**Migration**: Replace `specGenerator` with `discover`.

### Requirement: specGenerator settings
**Reason**: Renamed `specGenerator` to `discover` before `v1.0.0`.
**Migration**: Replace `specGenerator` with `discover`.

### Requirement: GitHub generator settings
**Reason**: Renamed `specGenerator` to `discover`, replaced `prefix` with `groups`, and added `assets`.
**Migration**: Rename `specGenerator` to `discover` and replace `prefix` with `groups`.

### Requirement: Helm generator settings
**Reason**: Renamed `specGenerator` to `discover` before `v1.0.0`.
**Migration**: Rename `specGenerator` to `discover`.
