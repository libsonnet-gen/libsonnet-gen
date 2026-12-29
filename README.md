# libsonnet-gen

Code generator for Jsonnet libraries.

`libsonnet-gen` turns schemas into Jsonnet helper libraries with `withXyz()`, `withXyzMixin()`, `mapXyz()`, and nested field builders:

| Input | Formats | Command or config `type` | Output |
|---|---|---|---|
| Kubernetes API (core and aggregated) | OpenAPI v2 (Swagger) and v3 (`/openapi/v3`), JSON or YAML | `generate kubernetes`, `"type": "kubernetes"` | `_gen/<group>/<version>/<kind>` with `new()` constructors and docsonnet |
| CustomResourceDefinitions | `apiextensions.k8s.io/v1` and `v1beta1`, multi-document YAML, `kind: List` | `generate kubernetes`, `"type": "kubernetes"` | Same layout as Kubernetes API |
| JSON Schema | Draft 4, 6, 7, 2019-09, and 2020-12, JSON or YAML, local and remote `$ref` | `generate jsonschema`, `"type": "jsonschema"` | Helpers in `gen.libsonnet` |
| OpenAPI (any API) | Swagger 2.0, OpenAPI 3.0, and OpenAPI 3.1, JSON or YAML | `generate openapi`, `"type": "openapi"` | One entry per schema in `gen.libsonnet` |
| Helm chart values | `values.schema.json`, `values.yaml`, or both; charts from repositories, OCI registries, archives, and directories | `generate helm`, `"type": "helm"` | Helpers in `gen.libsonnet` |

Every generated library is a directory with `main.libsonnet` as its entry point. Running `generate <type> -o DIR` and running `generate --config <name>.libsonnet-gen.json` produce identical files.

## Contents

- [Installation](#installation)
  - [Docker](#docker)
  - [Binary release](#binary-release)
  - [From source](#from-source)
- [Quick start](#quick-start)
- [Using a generated library](#using-a-generated-library)
  - [Generated helpers](#generated-helpers)
  - [Field names](#field-names)
- [Config files](#config-files)
  - [Discovering versions automatically](#discovering-versions-automatically)
- [Manifest](#manifest)
  - [install and libsonnet-gen.lock](#install-and-libsonnet-genlock)
  - [add, remove, update, outdated](#add-remove-update-outdated)
- [Helm charts](#helm-charts)
  - [Chart sources](#chart-sources)
  - [Values schema](#values-schema)
  - [Private repositories and registries](#private-repositories-and-registries)
- [Customizing](#customizing)
  - [`custom` patches](#custom-patches)
  - [Extensions](#extensions)
- [Output and reliability](#output-and-reliability)
- [Development](#development)
  - [Release notes and releases](#release-notes-and-releases)
- [Limitations](#limitations)

## Installation

### Docker

Pull the container image from GitHub Container Registry:

```bash
docker pull ghcr.io/libsonnet-gen/libsonnet-gen:<version>
```

### Binary release

Download a prebuilt archive from [GitHub Releases](https://github.com/libsonnet-gen/libsonnet-gen/releases):

```bash
curl -sL https://github.com/libsonnet-gen/libsonnet-gen/releases/latest/download/libsonnet-gen_linux_x86_64.tar.gz | tar xz
sudo mv libsonnet-gen /usr/local/bin/
```

### From source

Install with Go:

```bash
go install github.com/libsonnet-gen/libsonnet-gen@latest
```

## Quick start

```bash
# JSON Schema (file or URL)
libsonnet-gen generate jsonschema --schema https://json.schemastore.org/golangci-lint.json -o lib/golangci

# Schemas from an OpenAPI document
libsonnet-gen generate openapi --openapi petstore.yaml --include '^(Pet|Order)$' -o lib/petstore

# Helm chart values
libsonnet-gen generate helm --chart cert-manager --repo https://charts.jetstack.io --version v1.19.1 -o lib/cert-manager-values
libsonnet-gen generate helm --chart oci://ghcr.io/stefanprodan/charts/podinfo -o lib/podinfo-values

# Kubernetes CRDs or OpenAPI
libsonnet-gen generate kubernetes --crds https://example.com/certificates.yaml --groups cert-manager.io -o lib/cert-manager

# Multi-version library from a config file (any type)
libsonnet-gen generate --config libs/cert-manager/cert-manager.libsonnet-gen.json
libsonnet-gen generate --config libs/cert-manager/cert-manager.libsonnet-gen.json 1.19.1   # specific versions only
```

`generate <type>` also accepts `--name` (default: base name of `-o`), `--description`, `--patch-dir`, and `--extension-dir`. Flag names match the keys in library config files.

Global flags: `--debug` (or `LIBSONNET_GEN_DEBUG=true`), `--log-format text|json`, and `--version`. Logs go to stderr; stdout stays empty. The process stops cleanly on Ctrl-C and SIGTERM.

## Using a generated library

Import a Helm values library:

```jsonnet
local values = import 'lib/cert-manager-values/main.libsonnet';

values.withReplicaCount(2)
+ values.withCrds({ enabled: true })
+ values.prometheus.servicemonitor.withEnabled(true)
```

Import a Kubernetes library:

```jsonnet
local k = import 'k8s/1.35/main.libsonnet';
local deploy = k.apps.v1.deployment;
local container = k.core.v1.container;

deploy.new('web')
+ deploy.spec.withReplicas(3)
+ deploy.spec.template.spec.withContainers([
  container.withName('web') + container.withImage('nginx:1.27'),
])
```

### Generated helpers

For each field, `libsonnet-gen` creates these helpers:

| Helper | Generated for | Effect |
|---|---|---|
| `withXyz(value)` | Every field | Sets the field (arrays also accept a single value) |
| `withXyzMixin(value)` | Objects, maps, arrays | Merges into or appends to the existing value |
| `xyz.withAbc(...)` | Objects with known properties | Builds nested fields |
| `mapXyz(f)` | Arrays | Runs `std.map(f, super.xyz)` |
| `mapXyzByName(name, f)` | Arrays whose items have a `name` field | Transforms only the matching element |
| `xyz.withAbc(...)` | Arrays of objects | Builds a single item to pass to `withXyz` or `withXyzMixin` |

```jsonnet
local lib = import 'lib/config/main.libsonnet';

lib.withContainers([
  lib.containers.withName('app') + lib.containers.withImage('myapp:v1'),
  { name: 'sidecar', image: 'busybox' },
])
+ lib.mapContainersByName('app', function(c) c { image: 'myapp:v2' })
+ lib.mapTags(function(t) 'release-' + t)
```

For `jsonschema`, `openapi`, and `helm` libraries, the generator writes each field's description, allowed values (`enum`), and default as comments above its helpers. Objects with known properties also get `withXyz` and `withXyzMixin` so you can set them as a whole.

### Field names

Helper names are converted to Jsonnet identifiers, while the generated object keeps the exact original key:

| Field | Helper | Sets |
|---|---|---|
| `replicas` | `withReplicas` | `replicas` |
| `foo-bar`, `foo_bar`, `foo bar` | `withFooBar` | The original key |
| `$schema`, `@type` | `withSchema`, `withType` | `$schema`, `@type` |
| `1st` | `with1st` | `1st` |
| `my.dotted` | `withMyDotted` | The single key `my.dotted` |

When two fields map to the same helper name (for example, `url` and `URL`), the lowerCamelCase field keeps the plain name. The other field gets a renamed helper (`withURL` or a numeric suffix), and `libsonnet-gen` logs a warning.

## Config files

A library config file describes one library and is named `<name>.libsonnet-gen.json`. The file name defines the library name (letters, digits, `.`, `_`, and `-`). `generate --config <name>.libsonnet-gen.json` writes each target to `<config dir>/<output>/`. Relative paths resolve from the config file's directory. A single target may leave `output` empty to write directly into the config file's directory. Unknown fields are rejected, and all validation problems are reported together.

```json
{
  "type": "kubernetes",
  "description": "Generated Jsonnet library for CloudNativePG",
  "groups": "postgresql.cnpg.io",
  "patchDir": "custom",
  "extensionDir": "extensions",
  "specs": [
    {
      "output": "1.27.0",
      "crds": ["https://raw.githubusercontent.com/cloudnative-pg/cloudnative-pg/v1.27.0/config/crd/bases/postgresql.cnpg.io_clusters.yaml"]
    }
  ]
}
```

`groups`, `include`, `patchDir`, and `extensionDir` apply to every target; a target can override `groups` or `include`.

| `type` | Spec source fields | Filter |
|---|---|---|
| `kubernetes` (default) | `crds` (list) or `openapi` (one document or a list, such as per-group `/openapi/v3` documents) | `groups` (domain string or list of domains in normal API group order, such as `"cert-manager.io"`) |
| `jsonschema` | `schema` | None |
| `openapi` | `openapi` (one document or a list) | `include` regex selects schema names |
| `helm` | `helm`: `{ "chart", "repo", "version", "schemaMode", "auth" }` | None |

To declare multiple libraries in one file, use the [manifest](#manifest), `libsonnet-gen.json`.

A failing version does not stop the other versions; the run reports every failure and exits non-zero. Generating a Kubernetes target whose `groups` filter matches nothing fails instead of writing an empty library.

### Discovering versions automatically

Instead of writing `specs` by hand, add a `discover` block.

**CRDs from a GitHub repository directory** (`type: kubernetes`):

```json
{
  "groups": "postgresql.cnpg.io",
  "discover": {
    "type": "github",
    "repo": "https://github.com/cloudnative-pg/cloudnative-pg",
    "crdPath": "config/crd/bases"
  }
}
```

**CRDs from GitHub release assets** (`type: kubernetes`):

Use `assets` instead of `crdPath` when a project publishes CRD manifests as release attachments. Asset names accept `{version}` (output version without `versionPrefix`) and `{tag}` (exact release tag) placeholders, and must be file names without `/`.

```json
{
  "groups": "cert-manager.io",
  "discover": {
    "type": "github",
    "repo": "https://github.com/cert-manager/cert-manager",
    "assets": ["cert-manager.crds.yaml"],
    "versionLimit": 3
  }
}
```

| Field | Default | Description |
|---|---|---|
| `crdPath` | None | Directory of CRD manifests in the repository (mutually exclusive with `assets`) |
| `assets` | None | Release asset file name or list of names; supports `{version}` and `{tag}` (mutually exclusive with `crdPath`) |
| `versionLimit` | `10` | Newest N matching releases or tags (mutually exclusive with `versions`) |
| `versions` | None | Exact versions without `versionPrefix`; skips discovery |
| `versionPrefix` | `"v"` | Prefix prepended to `versions` to form the git ref or release tag |
| `includeVersions` | `^v?\d+\.\d+\.\d+$` | Regex filter on tag names |
| `dedupeCrds` | `true` | Skips versions whose CRD directory tree matches the previous version (`crdPath` mode) |

The library's `groups` (required for GitHub discovery), `patchDir`, and `extensionDir` apply to every discovered version. When a standalone `discover` library has a sibling `libsonnet-gen.lock`, `generate --config` replays the locked versions and source URLs without calling the GitHub listing APIs.

Set `GITHUB_TOKEN` to raise the GitHub API rate limit from 60 to 5,000 requests per hour (`GITHUB_TOKEN=$(gh auth token) libsonnet-gen generate ...`). The token is sent only to GitHub hosts.

**Helm chart versions** (`type: helm`), read from a chart repository's `index.yaml` or an OCI registry's tags:

```json
{
  "type": "helm",
  "discover": {
    "type": "helm",
    "chart": "oci://ghcr.io/stefanprodan/charts/podinfo",
    "versionLimit": 5
  }
}
```

Classic repositories use `repo` and `chart` (chart name). `includeVersions`, `versions`, `versionLimit`, `schemaMode`, and `auth` are supported.

## Manifest

A project with multiple libraries declares them in `libsonnet-gen.json` at its root. Each entry uses the same schema as `<name>.libsonnet-gen.json` plus `output`, so you can copy entries between the two formats. Setting a source field (`crds`, `openapi`, `schema`, or `helm`) directly on the entry declares a single version written straight into `output`.

```json
{
  "$schema": "https://raw.githubusercontent.com/libsonnet-gen/libsonnet-gen/main/schema/libsonnet-gen.schema.json",
  "libraries": {
    "cert-manager": {
      "output": "lib/cert-manager",
      "groups": "cert-manager.io",
      "discover": {
        "type": "github",
        "repo": "https://github.com/cert-manager/cert-manager",
        "assets": ["cert-manager.crds.yaml"],
        "versionLimit": 3
      }
    },
    "podinfo": {
      "output": "lib/podinfo",
      "type": "helm",
      "helm": { "chart": "oci://ghcr.io/stefanprodan/charts/podinfo", "version": "6.7.1" }
    }
  }
}
```

- The library name is the entry's key (letters, digits, `.`, `_`, and `-`).
- `output` is relative to the project root and must stay inside it. Outputs of different libraries cannot match or nest.
- Relative input paths (CRDs, schemas, local charts, `patchDir`, `extensionDir`, and TLS files) resolve from the project root.
- `$schema` enables editor completion and validation using [schema/libsonnet-gen.schema.json](schema/libsonnet-gen.schema.json).

```bash
libsonnet-gen init        # write an empty libsonnet-gen.json here; never overwrites
libsonnet-gen validate    # check it offline and read-only, reporting each problem with its JSON path
```

Commands locate the manifest in the current directory or the nearest parent, or accept `--manifest <file>`. `validate` checks syntax, unknown fields, validation rules, overlapping outputs, and local file existence without fetching or writing files. With `--log-format json`, each problem is emitted as a record with `path`, `library`, and `msg`:

```yaml
# .pre-commit-config.yaml
- repo: local
  hooks:
    - id: libsonnet-gen-validate
      name: libsonnet-gen validate
      entry: libsonnet-gen validate
      language: system
      files: ^libsonnet-gen\.json$
      pass_filenames: false
```

```yaml
# GitHub Actions
- run: libsonnet-gen --log-format json validate
```

### install and libsonnet-gen.lock

```bash
libsonnet-gen install                 # generate every library; skip those in sync
libsonnet-gen install podinfo         # install only selected libraries (nothing is pruned)
libsonnet-gen install --refresh       # re-resolve discovered versions and charts without a version
libsonnet-gen install --check         # CI: fail if anything is out of sync; fetches and writes nothing
libsonnet-gen install --frozen        # CI: install exactly what the lock records
```

`install` writes each library into its `output` (creating directories as needed) and updates `libsonnet-gen.lock` beside the manifest. Commit both files. For each library, the lock stores a digest of its entry and local inputs. For each version, it stores the discovered tag (and git ref) or resolved chart version, the sha256 digest of every source read, and a digest of the generated files. The lock is sorted, machine-independent, and contains no credentials.

- A library is skipped with no network requests when its entry, local inputs (CRD and schema files, local charts, patch and extension directories), generator version, and generated files on disk all match the lock. Extra files you add beside generated files are ignored.
- Discovered versions and charts without a `version` stay pinned to the lock until you pass `--refresh`.
- Libraries and versions removed from the manifest are pruned: generator-owned entries (`main.libsonnet`, `gen.libsonnet`, `_gen/`, `_custom/`, and `extensions/`) are deleted and empty directories removed. Other files remain.
- `install` refuses to overwrite generated files in a directory that the lock does not track unless you pass `--force`.
- `--frozen` fails when the manifest and lock disagree or when an upstream source changes, and never writes the lock.
- Libraries install in parallel (`--jobs`, default `4`) with deterministic results. A failing library keeps its previous files and lock entry while other libraries continue. Ctrl-C leaves no library half-written.

### add, remove, update, outdated

```bash
libsonnet-gen add podinfo oci://ghcr.io/stefanprodan/charts/podinfo
libsonnet-gen add cert-manager https://github.com/cert-manager/cert-manager --assets cert-manager.crds.yaml
libsonnet-gen add cnpg https://github.com/cloudnative-pg/cloudnative-pg --crd-path config/crd/bases
libsonnet-gen add petstore https://petstore3.swagger.io/api/v3/openapi.json --include '^Pet$' -o lib/pets
libsonnet-gen add golangci https://golangci-lint.run/jsonschema/golangci.jsonschema.json --dry-run
libsonnet-gen remove podinfo                 # entry, lock entry, and generated files (user files stay)
libsonnet-gen outdated [--json] [--exit-code]
libsonnet-gen outdated --config 'libs/*/*.libsonnet-gen.json'   # library files instead of the manifest
libsonnet-gen update [name...]               # bump versions pinned in the manifest, then install
libsonnet-gen update --config 'libs/*/*.libsonnet-gen.json' # update library files and per-library locks
```

`add <name> <source>` infers the library type from the source:
- Helm: an `oci://` chart, a chart name with `--repo`, a local chart directory, or a `.tgz` archive.
- Kubernetes (discovered from GitHub): a GitHub repository URL with `--crd-path` or `--assets`.
- Read once from a URL or file: OpenAPI documents (`openapi`), CRDs (`kubernetes`), or other JSON/YAML documents (`jsonschema`).

Pass `--type` to skip inference. Without `--groups`, Kubernetes API groups are derived from the CRDs (dropping redundant subdomains covered by a parent domain). Additional flags match `generate <type>` (`--groups`, `--include`, `--repo`, `--version`, `--schema-mode`, `--description`, `--patch-dir`, and `--extension-dir`), plus `--crd-path`, `--assets` (repeatable), `--username-env`, and `--password-env`. `-o` sets `output` (default: `lib/<name>`). The new entry is validated against the full manifest, appended without reformatting the rest of the file, and installed unless you pass `--no-install`.

`update` rewrites `helm.version` and `discover.versions` to the newest stable release and installs the changed libraries. A failing library keeps its previous values. Discovered versions and charts without a `version` stay pinned in the manifest lock; refresh them with `install --refresh`.

`outdated` prints each library's current and latest version without modifying files; `--exit-code` exits non-zero when an update is available. With `--config` (repeatable, globs allowed), it checks `<name>.libsonnet-gen.json` files without needing a manifest and reads any sibling `libsonnet-gen.lock` for `discover` libraries. For `crds`, `openapi`, and `schema` URLs, versions come from the URLs and the repository's GitHub tags (or release branches such as `release-1.35` when no tag matches). A library that reads several repositories gets one row per repository. Prereleases are ignored. Set `GITHUB_TOKEN` when checking many libraries.

With `update --config`, standalone libraries update in place along with their sibling `libsonnet-gen.lock`:
- For floating `discover` libraries, `update --config` compares upstream releases against the sibling `libsonnet-gen.lock`, refreshes the lock, and regenerates the library without editing the config file.
- For `discover` libraries with explicit `versions`, `update --config` bumps `discover.versions` to the newest release and refreshes the lock.
- For explicit GitHub URLs in `specs`, each target moves to the newest patch in its major/minor series. A newer minor or major release adds a target for every equally current variant while keeping older versions. Output prefixes and suffixes stay intact (`provider-aws/0.36.1` becomes `provider-aws/0.37.0`; `1.5.1-experimental` becomes `1.6.0-experimental`), and URLs keep the exact tag spelling. Umbrella outputs that do not match one of their source versions are patched in place and log a warning so you can add a new output manually. Release assets and same-directory JSON/YAML files not listed in the config are logged as warnings; unavailable inventory checks do not block an update.

Unrelated JSON formatting stays unchanged. If generation fails, `update --config` restores the previous config and lock while continuing to update other selected libraries.

The daily `update` workflow runs `update --config` and opens at most 10 pull requests, one per library. Publishing runs after a pull request merges.

## Helm charts

### Chart sources

| Flags | Source |
|---|---|
| `--chart app --repo https://charts.example.com` | Classic chart repository (`index.yaml`) |
| `--chart app --repo mycompany` | Repository added with `helm repo add mycompany ...` |
| `--chart oci://ghcr.io/org/charts/app[:1.2.3]` | OCI registry (only OCI form accepted; `--repo oci://...` is rejected) |
| `--chart ./app-1.2.3.tgz`, `--chart https://example.com/app-1.2.3.tgz` | Packaged chart archive |
| `--chart ./app` | Unpacked chart directory |

`--version` selects the chart version (`1.2.3` and `v1.2.3` both match); without it, `libsonnet-gen` picks the newest stable version. OCI chart layers are verified against their sha256 digest. Archives are read in memory with size limits and never extracted to disk.

### Values schema

`--schema-mode` (`schemaMode` in config) controls how the schema is built:

| Mode | Behavior |
|---|---|
| `auto` (default) | Uses `values.schema.json` when present; otherwise infers from `values.yaml` |
| `schema` | Uses `values.schema.json`; fails if the chart has none |
| `infer` | Always infers from `values.yaml` |
| `merge` | Starts with `values.schema.json` and adds keys, descriptions, and defaults found only in `values.yaml` |

Inference from `values.yaml` preserves YAML types (`replicas: 1` as integer, `tag: "1.0"` as string), leaves `null` untyped, treats `{}` as a free-form map, builds list item schemas as the union of all elements, and resolves anchors, aliases, and `<<` merge keys. Descriptions come from [helm-docs](https://github.com/norwoodj/helm-docs) `# -- text` comments, bitnami `## @param path text` annotations, or the comment block directly above a key (commented-out YAML is ignored).

If a schema fails to compile (for example, invalid keywords or regexes unsupported by Go), `libsonnet-gen` retries a reduced form. In `auto` mode, it falls back to inference as a last resort.

Subcharts bundled in `charts/` (archives or directories, at any depth) are included under their alias or name, each with its own schema or inference. Dependencies declared in `Chart.yaml` without being vendored (run `helm dependency build` first) and `import-values` are not included.

### Private repositories and registries

Credentials resolve in this order:

1. Explicit credentials: `--username` with `--password-stdin`, `LIBSONNET_GEN_HELM_USERNAME` / `LIBSONNET_GEN_HELM_PASSWORD`, or `"auth": {"usernameEnv": "REG_USER", "passwordEnv": "REG_PASS"}` in config (secrets are never stored in config files).
2. Stored Helm CLI logins: `repositories.yaml` (written by `helm repo add --username ...`, including `caFile`, `certFile`, `keyFile`, `insecure_skip_tls_verify`, and `pass_credentials_all`) and the registry config written by `helm registry login`, including the system credential store it references.
3. Anonymous access.

Helm files follow Helm's lookup order (`$HELM_REPOSITORY_CONFIG`, `$HELM_REGISTRY_CONFIG`, `$HELM_CONFIG_HOME`, `$XDG_CONFIG_HOME/helm`, then the platform default). Override them with `--repository-config` or `--registry-config`, or skip them with `--no-helm-credentials`.

TLS flags: `--ca-file`, `--cert-file`/`--key-file` (mTLS), and `--insecure-skip-tls-verify` (`caFile`, `certFile`, `keyFile`, and `insecureSkipTLSVerify` under `auth` in config).

Repository credentials are sent only to the repository's host (archives hosted elsewhere receive them only with `--pass-credentials`). Credentials are never sent over plain `http://` unless `--plain-http` is set, and secrets are redacted from logs and errors.

```bash
helm registry login registry.example.com          # once
libsonnet-gen generate helm --chart oci://registry.example.com/charts/app --version 1.2.3 -o lib/app

echo "$TOKEN" | libsonnet-gen generate helm --chart app --repo https://charts.example.com -o lib/app \
  --username ci --password-stdin
```

## Customizing

Generated code covers raw field setters and map helpers. Add hand-written helpers such as constructors (`deployment.new(name, replicas, containers)`) with patches or extensions.

### `custom` patches

`.libsonnet` files in `patchDir` are copied into `_custom/` for each version (preserving relative paths) and merged automatically into `main.libsonnet`. Example layout from `libs/k8s`:

```text
libs/k8s/
├── k8s.libsonnet-gen.json
└── custom
    └── core
        ├── apps.libsonnet           # Constructors for apps/v1 (daemonSet, deployment, statefulSet)
        ├── autoscaling.libsonnet    # Extends autoscaling/v1 and autoscaling/v2
        ├── batch.libsonnet          # Constructors for batch/v1 (cronJob)
        ├── core.libsonnet           # Constructors for core/v1
        ├── list.libsonnet           # Adds core.v1.List
        ├── rbac.libsonnet           # Adds helper functions to rbac objects
        └── volumeMounts.libsonnet   # Adds helper functions to mount volumes
```

```json
{ "patchDir": "custom/core", "specs": [{ "output": "<version>", "openapi": "..." }] }
```

### Extensions

Files in `extensionDir` are copied into `extensions/` and are not merged automatically. Import them explicitly:

```jsonnet
(import "github.com/jsonnet-libs/k8s-libsonnet/1.21/main.libsonnet")
+ (import "github.com/jsonnet-libs/k8s-libsonnet/extensions/<name>.libsonnet")
```

## Output and reliability

- All files are rendered and validated in memory first. If any file is invalid Jsonnet, nothing is written and the previous library stays intact.
- Regeneration removes generator-owned entries (`gen.libsonnet`, `main.libsonnet`, `_gen/`, `_custom/`, and `extensions/`) before writing, so removed kinds do not linger. Other files in the directory stay intact.
- Single-file output (`-o`) is written atomically.
- HTTP requests time out after 60s and retry with exponential backoff on network errors, HTTP 429, and 5xx responses (honoring `Retry-After`). Responses are capped at 512 MiB.

## Development

```bash
make            # list targets
make build      # ./libsonnet-gen
make all        # go vet, golangci-lint, gofmt check, race tests (same as CI)
make go/lint    # golangci-lint only (version pinned in mise.toml)
make libs/k8s VERSIONS="1.35"
make test/golden
```

See [TESTING.md](TESTING.md) for details on the test suite.

### Release notes and releases

Every pull request with a user-facing change adds a note with [changie](https://changie.dev) (installed by `mise install`). CI rejects pull requests without one unless they only touch docs, tests, CI, or `libs/`, or carry the `skip-changelog` label.

```bash
make changelog/new                         # add a note: Added, Changed, Removed, Fixed, or Security
make changelog/preview                     # preview release notes for the next version
make release/notes                         # write .changes/<version>.md (VERSION=auto|patch|minor|vX.Y.Z, PRERELEASE=alpha.1)
git add .changes && git commit -m 'release: v0.7.0'
git tag v0.7.0 && git push origin HEAD v0.7.0
```

Pushing a tag triggers GoReleaser, which publishes `.changes/<tag>.md` as the GitHub release notes. Before v1.0.0, breaking changes bump the minor version.

## Limitations

- `openapi`, `jsonschema`, and `helm` libraries place all helpers in one `gen.libsonnet`. Referenced schemas are expanded inline, so large specs yield large files (GitHub's REST API description produces about 330k lines).
- `anyOf` and `oneOf` alternatives are emitted as the union of their properties. `not`, `if`/`then`/`else` conditions, and `patternProperties` names are not modeled.
- Nested map helpers (`mapXyz` inside a `mapXyz` transform) are not supported because they rely on `super`. Use `std.map` directly for nested arrays:
  ```jsonnet
  lib.mapContainers(function(c) c {
    ports: std.map(function(p) p { containerPort: 8080 }, super.ports),
  })
  ```
