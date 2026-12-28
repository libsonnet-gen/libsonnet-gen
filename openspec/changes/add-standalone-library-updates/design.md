# Design

## Context

Manifest updates already edit pins and reinstall changed libraries, while `outdated --config` discovers releases in standalone URLs. The installer can record one library's lock at an arbitrary root. The 98 package configs need target-aware updates, independent locks, and no network access in tests.

## Goals / Non-Goals

**Goals:**
- Reuse discovery, JSON editing, and install/lock behavior instead of adding a parallel generator.
- Make updates deterministic and safe across decorated outputs, variants, multiple sources, and upstream tag styles.
- Keep failures isolated to one library.

**Non-Goals:**
- Infer umbrella release versions that are absent from configured sources.
- Change manifest-based update semantics or add the daily workflow.

## Decisions

### Preserve exact upstream refs
Keep each selected tag or branch ref alongside its numeric version. Patch and latest calculations still compare numeric components, but URL rewriting uses the exact selected ref rather than assuming the old URL's `v` style. `outdated` continues to display numeric versions.

### Plan each target and variant independently
For every source in a target, select the newest same-minor patch and newest overall release. Update every existing target first. Then prepend additions for all eligible targets, including equally current standard and experimental variants, in their original relative order.

A source whose version appears in the target output supplies the output-version mapping. Replace that version substring while preserving all prefix, directory, and suffix text. This covers `provider-aws/0.36.1` and `1.5.1-experimental` without treating the whole output as a version.

For multiple sources with no output-version mapping, patch compatible sources but do not invent an umbrella target. Warn when a new series needs manual output selection. This avoids choosing an unrelated component version for Flux-style outputs.

### Apply format-preserving edits in two phases
Use byte-offset JSON edits for existing output and URL fields, then prepend new targets after all original indices have been applied. Validate and atomically save the resulting standalone config. This preserves unrelated array forms and formatting instead of marshaling the entire document.

### Reuse the installer for locks and rollback
Run the installer with a synthetic one-library manifest rooted at the config directory and adoption enabled. The existing lock format therefore records source and file digests beside the config without changing other libraries.

Read the prior lock before saving. If generation fails, restore the original config and prior lock bytes, or remove a newly created lock when none existed. Continue with other selected configs and aggregate failures.

### Treat inventory checks as advisory
Generation is the authoritative check that configured URLs exist. Additional release-asset and same-directory tree listings identify unlisted JSON/YAML documents. Inventory errors become warnings because they must not reject valid sources.

### Prove edge cases offline and once live
Use local HTTP servers for refs, exact tag styles, release assets, raw trees, and CRDs. Cover decorated outputs, tied variants, multi-source targets, lock determinism, idempotency, and rollback. Run `cert-manager` twice against the real API as an acceptance check; the second run must be a no-op.

## Risks / Trade-offs

- Umbrella outputs cannot be automated safely → require manual output selection and warn.
- Additional GitHub inventory calls consume rate limit → cache release listings, make inventory advisory, and require `GITHUB_TOKEN` for large runs.
- Generation may fail after config editing → restore config and lock, continue other libraries, and return an error.
- Unsupported URL forms cannot be versioned automatically → report them as not updatable rather than rewriting heuristically.

## Migration Plan

Existing manifests and locks are unchanged. The first successful standalone update creates a per-library lock and `.gitignore` permits committing it. Rollback restores the prior config and lock and regenerates from them; no data migration is required.
