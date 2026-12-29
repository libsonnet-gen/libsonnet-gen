# Design: `discover`, release assets, and `groups`

## Config schema
- `Config.Discover` replaces `Config.SpecGenerator` (`json:"discover,omitempty"`).
- `Discover.Assets` (`StringList`, `json:"assets,omitempty"`) is supported only when `type` is `"github"`, accepts file names without `/`, and is mutually exclusive with `crdPath`.
- `Config.Groups` and `Target.Groups` (`StringList`, `json:"groups,omitempty"`) replace `Prefix`. Each entry matches `^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`.
- `StringList.MarshalJSON` encodes a single-element list as a JSON string and multi-element lists as arrays.
- Pre-`v1.0.0` policy: `specGenerator`, `prefix`, and `--prefix` are rejected as unknown fields or undefined flags.

## Group regex conversion
- `kubernetes.GroupsRegex(groups []string)` validates domains without importing `pkg/config`, reverses each domain's labels, escapes regex metacharacters, and emits `^(rev1|rev2)\..*` (or `^rev\..*` for a single group).
- `infer.CompactGroups` sorts, deduplicates, and drops subdomains already covered by a parent domain (for example, `acme.cert-manager.io` is dropped when `cert-manager.io` is present).

## GitHub release-asset discovery
- When `assets` is set, discovery paginates `/repos/{owner}/{repo}/releases?per_page=100`, skips drafts, prereleases matching `includeVersions`, and releases missing any required asset, and expands `{version}` and `{tag}` placeholders.
- `Pin.URLs` stores fetched `http://`/`https://` URLs from `libsonnet-gen.lock` via `pipeline.PinFromLock`, allowing `crdPath` and `assets` replay with zero listing or tree API calls.

## Standalone `discover` lifecycle
- `pipeline.FromConfigFile` reads any sibling `libsonnet-gen.lock` and applies `PinFromLock` when `cfg.Discover != nil`.
- `outdated --config` reads any sibling `libsonnet-gen.lock` for each library file.
- `update --config` bumps `discover.versions` via `manifest.SetJSONValue` when versions are pinned, or checks `install.Outdated` against the sibling lock when floating, then runs `install.Run` with `Refresh: true`.
- `scripts/open-library-updates.sh` guards `git checkout` and `git add` on `libsonnet-gen.lock` with `[ -f "${lock}" ]`, resets `update/${name}` with `git switch -C`, fetches existing remote branch refs, and pushes with `--force-with-lease`.

## Ansible publishing
- `ansible/inventory.py` reads versions from `specs`, then from sibling `libsonnet-gen.lock`, then from `discover.versions`.
- `ansible/publish.yml` discovers generated version subdirectories after generation when inventory `versions` is empty.
