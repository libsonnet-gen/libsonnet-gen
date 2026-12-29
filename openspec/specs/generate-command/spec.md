# generate-command Specification

## Purpose

`libsonnet-gen generate` builds a library directory: every target of a `<name>.libsonnet-gen.json` (any library type), optionally limited to some versions, or one library from flags with `generate <type>`.

## Requirements

### Requirement: Generate from a config file
`generate` SHALL require `--config` (`-c`), naming a `<name>.libsonnet-gen.json` file, and generate every target into `<config dir>/<output>/`, or into the config's directory for a single target without `output`. There is no default file name. It SHALL write nothing to stdout.

#### Scenario: Default config
- **WHEN** `libsonnet-gen generate --config libs/k8s/k8s.libsonnet-gen.json` runs and the file has targets `1.35` and `1.34`
- **THEN** `libs/k8s/1.35/` and `libs/k8s/1.34/` are generated

#### Scenario: No config
- **WHEN** `libsonnet-gen generate` runs without `--config`
- **THEN** it fails because `--config` is required

### Requirement: Targets come from specs or discovery
The targets SHALL be the config's `specs`, or the versions discovered by its `discover` block. For standalone `discover` configs, `generate --config` SHALL replay versions and recorded URLs from a sibling `libsonnet-gen.lock` when present. A discovery error SHALL abort before anything is generated, wrapped as `discover: <err>`.

#### Scenario: Discovery fails
- **WHEN** the GitHub API is unreachable for an unlocked `discover` config
- **THEN** the run fails with `discover: …` and writes no library directory

#### Scenario: Sibling lock replay
- **WHEN** `generate --config` runs on a `discover` config with a sibling `libsonnet-gen.lock`
- **THEN** it generates the locked versions using the recorded URLs without listing upstream releases

### Requirement: Restrict to versions
Positional arguments SHALL restrict generation to the targets whose `output` equals one of them. If any argument matches no target, the run MUST fail before generating anything with `unknown version(s) <list>; available: <sorted outputs>`.

#### Scenario: One version
- **WHEN** `libsonnet-gen generate --config libs/k8s/k8s.libsonnet-gen.json 1.35` runs
- **THEN** only `1.35` is generated

#### Scenario: Unknown version
- **WHEN** the argument `9.9` matches no target
- **THEN** the run fails with `unknown version(s) 9.9; available: …` and nothing is generated

### Requirement: Failures are isolated per target
Targets SHALL be generated one at a time, in order. A failing target SHALL be logged as `failed to generate version` and the remaining targets SHALL still run. If any target failed, the run SHALL fail with `<failed> of <attempted> versions failed: ` followed by one `<output>: <error>` entry per failure.

#### Scenario: One of three fails
- **WHEN** the second of three targets cannot fetch its CRDs
- **THEN** the first and third are written, and the run fails with `1 of 3 versions failed` naming the second

### Requirement: Cancellation between targets
The run SHALL check for cancellation before each target and stop with the cancellation error.

#### Scenario: Interrupted
- **WHEN** the run is cancelled while the first of two targets is generating
- **THEN** the second target is not started

### Requirement: Helm authentication flags
`generate` SHALL accept the Helm authentication flags described in the `helm-credentials` capability and apply them to every Helm target and Helm version discovery.

#### Scenario: Registry login for a Helm config
- **WHEN** `generate --username u --password-stdin` runs for a `helm` config
- **THEN** those credentials are used for the chart's repository or registry

### Requirement: Generate from flags
`generate kubernetes|jsonschema|openapi|helm` SHALL build one library from flags: `--crds`, `--openapi`, `--groups` (`--group`) for `kubernetes`; `--schema` for `jsonschema`; `--openapi`, `--include` for `openapi`; `--chart`, `--repo`, `--version`, `--schema-mode` for `helm`. `--prefix` MUST be rejected as undefined.

#### Scenario: Kubernetes with groups
- **WHEN** `libsonnet-gen generate kubernetes --crds widgets.crd.yaml --groups example.com -o lib/widgets` runs
- **THEN** `lib/widgets/main.libsonnet`, `gen.libsonnet`, and `_gen/` are written

### Requirement: Library flags
Every `generate <type>` SHALL require `-o/--output DIR` and accept `--name` (default: the base name of `DIR`), `--description`, `--patch-dir` and `--extension-dir`. The name MUST follow the library name rules. `generate helm` SHALL also accept the Helm authentication flags.

#### Scenario: Name from the output directory
- **WHEN** `generate jsonschema --schema s.json -o lib/golangci` runs without `--name`
- **THEN** the library is named `golangci`

### Requirement: Output directly into -o
`generate <type>` SHALL write the library directly into `DIR`, with no version subdirectory, and SHALL write nothing to stdout.

#### Scenario: Helm values library
- **WHEN** `libsonnet-gen generate helm --chart oci://ghcr.io/stefanprodan/charts/podinfo -o lib/podinfo` runs
- **THEN** `lib/podinfo/main.libsonnet` and `lib/podinfo/gen.libsonnet` are written and stdout is empty

### Requirement: Same output as a config
`generate <type>` SHALL write exactly the files, byte for byte, that `generate --config` writes for a `<name>.libsonnet-gen.json` with the same settings and a single target without `output`.

#### Scenario: Parity
- **WHEN** `generate openapi --openapi petstore.yaml --include '^Pet' -o a/lib` and `generate --config b/lib.libsonnet-gen.json` (same settings, one target, no output) run
- **THEN** `a/lib/` and `b/` hold identical library files

### Requirement: Generate needs a config or a type
`generate` without `--config` and without a type MUST fail with `--config is required (or use generate kubernetes|jsonschema|openapi|helm)`.

#### Scenario: Bare generate
- **WHEN** `libsonnet-gen generate` runs
- **THEN** it fails naming both forms
