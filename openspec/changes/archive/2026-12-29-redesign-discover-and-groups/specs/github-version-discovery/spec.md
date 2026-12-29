# Spec Delta

## ADDED Requirements

### Requirement: Release asset discovery
When `discover.assets` is set, discovery SHALL list GitHub releases, skip drafts, prereleases matching `includeVersions`, and releases missing any required asset, and expand `{version}` and `{tag}` placeholders.

#### Scenario: Missing asset skipped
- **WHEN** a newer release lacks a configured asset file name
- **THEN** discovery skips that release and keeps older matching releases

### Requirement: URL replay from pins
When `Pin.URLs` is populated from a lockfile, discovery SHALL return targets using those URLs without making listing or git tree API requests.

#### Scenario: Locked replay
- **WHEN** discovery runs with pinned refs and recorded URLs
- **THEN** no GitHub listing or tree requests are sent

### Requirement: Groups from discovery
GitHub discovery SHALL require library-level `groups` in normal domain order and apply them to every discovered target.

#### Scenario: Missing groups
- **WHEN** a GitHub `discover` block omits library-level `groups`
- **THEN** validation fails with `groups is required with github discovery`

## REMOVED Requirements

### Requirement: Prefix from the generator
**Reason**: Replaced regex `prefix` with normal-domain-order `groups` and renamed `specGenerator` to `discover`.
**Migration**: Replace `prefix` with `groups` in normal domain order (for example `cert-manager.io`).
