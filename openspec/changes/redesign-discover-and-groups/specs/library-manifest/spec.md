# Spec Delta

## MODIFIED Requirements

### Requirement: Library entries
The manifest SHALL have a `libraries` object that maps a library name to its entry. An entry SHALL have the shape of a `<name>.libsonnet-gen.json` file (`type`, `description`, `groups`, `include`, `patchDir`, `extensionDir`, `specs` or `discover`) plus a required `output`.

#### Scenario: Library generated from the manifest
- **WHEN** the manifest declares `"cert-manager": {"output": "lib/cert-manager", "groups": "cert-manager.io", "discover": {"type": "github", "repo": "https://github.com/cert-manager/cert-manager", "assets": ["cert-manager.crds.yaml"]}}`
- **THEN** it generates as if `cert-manager.libsonnet-gen.json` held those settings without `output`

### Requirement: Parity with library files
Every library that a `<name>.libsonnet-gen.json` can describe SHALL be expressible as a manifest entry and SHALL generate byte-identical files. This includes multiple versions, version subdirectories, `discover` blocks, Helm auth, and patch and extension directories.

#### Scenario: Existing library files
- **WHEN** each `libs/<name>/<name>.libsonnet-gen.json` becomes a manifest entry with `output` `libs/<name>`
- **THEN** every entry validates and matches `generate --config`

### Requirement: Single-version shorthand
An entry SHALL accept one source field (`crds`, `openapi`, `schema`, or `helm`) directly instead of `specs`, declaring one target written into `output`. Using the shorthand together with `specs` or `discover` MUST be rejected.

#### Scenario: Shorthand mixed with discover
- **WHEN** an entry sets both `helm` and `discover`
- **THEN** validation fails naming the library and both fields
