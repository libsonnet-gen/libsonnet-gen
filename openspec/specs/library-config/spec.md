# library-config Specification

## Purpose

A single-library file, `<name>.libsonnet-gen.json`, describes one library: its type (the name comes from the file name), its filters and patches, and the targets (versions) to generate, either listed or discovered.

## Requirements

### Requirement: Strict parsing
The config SHALL be JSON. Unknown fields MUST be rejected. A file that cannot be read MUST fail with `failed to read config file: <err>`. Parse and validation errors SHALL be prefixed `<file>: invalid config: `.

#### Scenario: Typo in a field
- **WHEN** a config contains `"crdz": []`
- **THEN** loading fails with `unknown field "crdz"`

### Requirement: All problems reported together
Validation SHALL collect every problem in the config and report them in one multi-error.

#### Scenario: Two problems
- **WHEN** a config has an invalid `type` and two targets with the same `output`
- **THEN** both problems are reported in one error

### Requirement: Library type
`type` SHALL default to `kubernetes` and MUST be one of `kubernetes`, `jsonschema`, `openapi`, `helm`, else `type %q is invalid, must be one of kubernetes, jsonschema, openapi, helm`.

#### Scenario: Default type
- **WHEN** a config omits `type`
- **THEN** it is a `kubernetes` library

### Requirement: Paths relative to the config file
Relative `output`, `crds`, `openapi`, `schema`, `patchDir`, `extensionDir`, `helm.auth` file paths, and a local `helm.chart` without `repo`, SHALL be resolved against the config file's directory, not the current directory. URLs and absolute paths SHALL be used as given. There is no `outputDir`; it MUST be rejected as an unknown field.

#### Scenario: Run from elsewhere
- **WHEN** `generate --config libs/k8s/k8s.libsonnet-gen.json` runs from the repository root and a target has `"output": "1.35"`
- **THEN** output goes to `libs/k8s/1.35/`

### Requirement: Target output
Each target's `output` MUST be a relative path inside the config file's directory, else `specs[i]: output %q must be a relative path inside the config file's directory`. `output` MAY be empty only when there is a single target, else `specs[i]: output may be empty only when there is a single target`; that target is written into the config file's directory. Outputs MUST be unique, else `specs[i]: output %q is already used by specs[j]`.

#### Scenario: Escaping output
- **WHEN** a target has `"output": "../x"`
- **THEN** validation fails with `specs[0]: output "../x" must be a relative path inside the config file's directory`

#### Scenario: Single target without output
- **WHEN** a config's only target has no `output`
- **THEN** the library is written into the config file's directory

#### Scenario: Duplicate output
- **WHEN** two targets use `"output": "1.35"`
- **THEN** validation fails naming both indexes

### Requirement: Source fields per type
Each target SHALL set exactly the source field its type allows: `crds` or `openapi` for `kubernetes` (not both), `openapi` for `openapi`, `schema` for `jsonschema`, `helm` for `helm`. Other combinations MUST fail with `specs[i]: "x" is not supported for type "t" (expected one of …)` or `specs[i]: one of … is required for type "t"`.

#### Scenario: Wrong field
- **WHEN** a `jsonschema` target sets `crds`
- **THEN** validation fails with `"crds" is not supported for type "jsonschema"`

#### Scenario: CRDs and OpenAPI together
- **WHEN** a `kubernetes` target sets `crds` and `openapi`
- **THEN** validation fails with `crds and openapi are mutually exclusive`

### Requirement: openapi string or list
`openapi` SHALL accept one string or a list of strings. An empty string counts as unset. Any other JSON type MUST fail with `must be a string or a list of strings`.

#### Scenario: Several documents
- **WHEN** a target sets `"openapi": ["a.json", "b.json"]`
- **THEN** both documents are loaded for that target

### Requirement: Helm target
A `helm` object SHALL require `chart` and accept `repo`, `version`, `schemaMode` (default `auto`; `auto`, `schema`, `infer`, `merge`) and `auth`. An OCI chart SHALL be written only as `chart: oci://<registry>/<path>/<name>`. A `repo` containing `://` MUST use `http` or `https`; otherwise it is the name of a repository added with `helm repo add`.

#### Scenario: Named repository
- **WHEN** `"repo": "bitnami"` is set
- **THEN** it is looked up in the Helm CLI's repositories file

#### Scenario: OCI repo
- **WHEN** `"repo": "oci://ghcr.io/o"` is set
- **THEN** validation fails: the repo must be an http(s):// URL or the name of a repository added with `helm repo add` (for OCI, set chart to oci://<registry>/<path>/<name>)

#### Scenario: Bad scheme
- **WHEN** `"repo": "ftp://charts.example.com"` is set
- **THEN** validation fails with the same message

### Requirement: Helm auth settings
`helm.auth` SHALL accept `usernameEnv`, `passwordEnv`, `caFile`, `certFile`, `keyFile`, `insecureSkipTLSVerify`, `plainHttp` and `passCredentials`. `usernameEnv` and `passwordEnv` MUST be set together, as MUST `certFile` and `keyFile`. Secrets MUST NOT be stored in the config, only the names of environment variables.

#### Scenario: Half a pair
- **WHEN** `auth` sets `certFile` without `keyFile`
- **THEN** validation fails

### Requirement: Library file name
A single-library config file MUST be named `<name>.libsonnet-gen.json`, else `config file %q must be named <name>.libsonnet-gen.json`. `<name>` SHALL be the library name. It MUST start with a letter or digit and contain only letters, digits, `.`, `_` and `-`. A file holds exactly one library; several libraries belong in the manifest `libsonnet-gen.json`.

#### Scenario: Name from the file
- **WHEN** `libs/cert-manager/cert-manager.libsonnet-gen.json` is loaded
- **THEN** the library is named `cert-manager`

#### Scenario: Old file name
- **WHEN** a file named `config.json` is loaded
- **THEN** loading fails with `config file "config.json" must be named <name>.libsonnet-gen.json`

#### Scenario: libName key
- **WHEN** a config contains `"libName": "x"`
- **THEN** loading fails with `unknown field "libName"`

### Requirement: Library-level filters
Kubernetes configs SHALL filter definitions with `groups` (a domain string or list in normal domain order) at the library level, overridable per target. OpenAPI configs SHALL use `include` (library or target, target wins) as a Go regular expression. Setting `prefix` SHALL be rejected as an unknown field.

#### Scenario: Regex rejected
- **WHEN** `groups` is set to `^io\.x\..*`
- **THEN** validation fails stating it must be a domain name

#### Scenario: Target override
- **WHEN** the library sets `"groups": "a.io"` and one target sets `"groups": "b.io"`
- **THEN** that target filters by `b.io` and the others by `a.io`

### Requirement: Library-level patches
`patchDir` and `extensionDir` SHALL be set at the library level and apply to every target, listed or discovered. Targets and generators MUST NOT set them.

#### Scenario: Target patchDir
- **WHEN** a target sets `"patchDir": "custom"`
- **THEN** loading fails with `unknown field "patchDir"`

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
