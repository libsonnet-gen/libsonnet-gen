# Tasks

- [x] Rename `specGenerator` to `discover` and add GitHub `assets` discovery in `pkg/config`, `pkg/discovery`, `pkg/pipeline`, `pkg/install`, and `schema/libsonnet-gen.schema.json`.
- [x] Replace regex `prefix` / `--prefix` with normal-domain-order `groups` / `--groups` (`--group`) across config, compiler, pipeline, infer, and CLI flags.
- [x] Add `Pin.URLs` replay in `pipeline.FromConfigFile` and sibling lock support in `outdated --config` and `update --config`.
- [x] Update `ansible/inventory.py`, `ansible/publish.yml`, and `ansible/templates/README.md.j2` for `discover` libraries.
- [x] Fix missing lockfile staging and stale branch push in `scripts/open-library-updates.sh` and add regression test.
- [x] Migrate all 98 `libs/*/*.libsonnet-gen.json` files from `prefix` to `groups` (adding `groups` to `aws-rds-controller`).
- [x] Update `AGENTS.md`, `README.md` (with table of contents and style pass), OpenSpec delta specs, and changie notes.
- [x] Add unit and integration tests for `discover`, `assets`, `groups`, lock replay, and standalone `discover` updates.
