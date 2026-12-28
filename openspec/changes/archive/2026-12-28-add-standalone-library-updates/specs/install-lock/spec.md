# Spec Delta

## ADDED Requirements

### Requirement: Standalone library locks
A successful `update --config` SHALL write `libsonnet-gen.lock` beside the standalone config with only that library's entry. Updating one library MUST NOT change another library's config or lock.

#### Scenario: Independent update pull requests
- **WHEN** two libraries in sibling directories have their own configs and locks and only the first is updated
- **THEN** only the first library's generated files, config and lock change

### Requirement: Standalone lock contents
A standalone lock SHALL use the existing deterministic format and record input, source and generated-file digests. It MUST NOT contain timestamps, absolute paths or credentials.

#### Scenario: Reproducible update
- **WHEN** the same standalone config and sources are updated on two machines with the same generator version
- **THEN** the resulting lock files are identical
