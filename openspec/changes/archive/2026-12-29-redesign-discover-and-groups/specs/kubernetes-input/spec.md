# Spec Delta

## ADDED Requirements

### Requirement: Group selection
Definitions SHALL be selected by reversing each normal-order domain in `groups` into a prefix regular expression. Definitions whose `metadata` refers to `ListMeta` SHALL always be excluded, and definitions whose `metadata` refers to another type SHALL be kept. Invalid domains MUST fail; no match MUST fail rather than writing an empty library.

#### Scenario: Wrong group
- **WHEN** CRDs in group `cert-manager.io` are loaded with `"groups": "example.io"`
- **THEN** generation fails with `no definitions match`

#### Scenario: Resource with metadata ref outside groups
- **WHEN** a Kubernetes OpenAPI resource whose `metadata` is `$ref` to `ObjectMeta` does not match `groups`
- **THEN** it is still included

## REMOVED Requirements

### Requirement: Prefix selection
**Reason**: Replaced regex `prefix` with normal-domain-order `groups` before `v1.0.0`.
**Migration**: Replace regex `prefix` values with `groups` domain names (for example `cert-manager.io`).
