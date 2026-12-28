# Proposal

## Why

The 98 package library configs pin versions in explicit targets and GitHub URLs, which `update` cannot change. Updating them manually is error-prone, and a shared lock would make independent update pull requests conflict.

## What Changes

- Add repeatable, glob-aware `update --config` for standalone library files and a `make libs/update` convenience target.
- Move existing targets to the newest patch in their release series and add targets for newer minor or major releases while retaining old versions.
- Preserve output-directory decorations, support every equally current variant, and retain each upstream ref's exact tag style.
- Handle multi-source targets without guessing an umbrella output version; warn when a new series needs manual output selection.
- Preserve unrelated JSON formatting and regenerate changed libraries with independent per-library locks.
- Validate configured sources and warn about unlisted release assets or same-directory JSON/YAML files.
- Restore the previous config and lock after a failed update, then report all failures.
- Document the behavior and add offline tests plus a live `cert-manager` acceptance check.

The daily update workflow, all-98 publishing rollout, and changes to manifest-based `update` behavior are out of scope.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `manifest-update`: standalone config selection, target version changes, output-path preservation, source validation, and failure behavior.
- `install-lock`: independent lock files beside standalone library configs.

## Impact

The CLI update command, release discovery, format-preserving JSON editing, standalone config saving, install orchestration, library lock files, Make targets, documentation, and tests. A Changie note is required because this adds CLI behavior.
