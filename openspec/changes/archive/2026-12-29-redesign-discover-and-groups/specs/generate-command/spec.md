# Spec Delta

## MODIFIED Requirements

### Requirement: Targets come from specs or discovery
The targets SHALL be the config's `specs`, or the versions discovered by its `discover` block. For standalone `discover` configs, `generate --config` SHALL replay versions and recorded URLs from a sibling `libsonnet-gen.lock` when present. A discovery error SHALL abort before anything is generated, wrapped as `discover: <err>`.

#### Scenario: Discovery fails
- **WHEN** the GitHub API is unreachable for an unlocked `discover` config
- **THEN** the run fails with `discover: …` and writes no library directory

#### Scenario: Sibling lock replay
- **WHEN** `generate --config` runs on a `discover` config with a sibling `libsonnet-gen.lock`
- **THEN** it generates the locked versions using the recorded URLs without listing upstream releases

### Requirement: Generate from flags
`generate kubernetes|jsonschema|openapi|helm` SHALL build one library from flags: `--crds`, `--openapi`, `--groups` (`--group`) for `kubernetes`; `--schema` for `jsonschema`; `--openapi`, `--include` for `openapi`; `--chart`, `--repo`, `--version`, `--schema-mode` for `helm`. `--prefix` MUST be rejected as undefined.

#### Scenario: Kubernetes with groups
- **WHEN** `libsonnet-gen generate kubernetes --crds widgets.crd.yaml --groups example.com -o lib/widgets` runs
- **THEN** `lib/widgets/main.libsonnet`, `gen.libsonnet`, and `_gen/` are written
