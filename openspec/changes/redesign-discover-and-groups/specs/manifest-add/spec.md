# Spec Delta

## MODIFIED Requirements

### Requirement: Infer GitHub CRD sources
A `github.com/<owner>/<repo>` URL SHALL become a `kubernetes` entry with a `discover` block, requiring exactly one of `--crd-path` or `--assets`. Without `--groups`, compacted library-level `groups` SHALL be derived from the CRDs of the newest matching version, dropping subdomains covered by a parent domain.

#### Scenario: Derived groups from release assets
- **WHEN** `add cert-manager https://github.com/cert-manager/cert-manager --assets cert-manager.crds.yaml` runs on CRDs in `cert-manager.io` and `acme.cert-manager.io`
- **THEN** the entry sets `"groups": "cert-manager.io"` and `discover.assets`

#### Scenario: Missing source flag
- **WHEN** a GitHub URL is added without `--crd-path` or `--assets`
- **THEN** the command fails asking for `--crd-path` or `--assets`

### Requirement: Explicit type and fields
`--type` SHALL skip inference. `add` SHALL accept `--groups` (`--group`), `--include`, `--repo`, `--version`, `--schema-mode`, `--description`, `--patch-dir`, `--extension-dir`, `--crd-path`, `--assets` (`--asset`), `--username-env`, and `--password-env`. Flags that do not apply to the resulting type MUST fail.

#### Scenario: Assets on non-GitHub source
- **WHEN** `--assets crds.yaml` is passed for a non-GitHub CRD URL
- **THEN** the command fails stating `--assets` applies only to GitHub repositories
