# Tasks

## 1. Exact refs and output mappings

- [x] 1.1 Preserve exact selected tag/branch refs during discovery and URL rewriting; verify mixed `v` and non-`v` fixtures generate valid URLs.
- [x] 1.2 Replace only the mapped version portion of decorated outputs; verify `provider-aws/0.36.1` and `1.5.1-experimental` tests retain their decorations.

## 2. Target planning

- [x] 2.1 Patch existing targets and prepend additions for every eligible tied variant; verify standard and experimental targets both advance.
- [x] 2.2 Update every source in multi-source targets and warn when no output mapping exists; verify Flux-style tests never invent an umbrella version or select an unrelated target.

## 3. Safe editing and per-library locks

- [x] 3.1 Apply existing JSON edits before prepending additions and validate standalone saves; verify formatting, array forms, and original target indices remain correct.
- [x] 3.2 Reuse the installer for per-library locks and restore config and lock on failure; verify deterministic locks, adoption, idempotency, and rollback tests pass.

## 4. CLI, inventory, and documentation

- [x] 4.1 Wire `update --config` and `make libs/update`, aggregate isolated failures, and verify flag validation and continued updates after one failure.
- [x] 4.2 Validate sources through generation and add advisory asset/tree inventory checks; verify unlisted-file and inventory-failure warnings.
- [x] 4.3 Update README, AGENTS, and Changie, remove direct main-spec edits in favor of this change's deltas, and verify documentation describes actual behavior.

## 5. Integration acceptance

- [x] 5.1 Run `make all` and verify every offline test and lint check passes without network access.
- [x] 5.2 Run the real `cert-manager` update twice against a temporary config and verify the first creates expected targets and lock while the second is a no-op.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result.
