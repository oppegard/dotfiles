# Manage nit skills with global mise

Approved and implemented on 2026-12-28. Local verification passed.
The full machine bootstrap check runs on disposable CI runners.

## Goal

Install the five [nit skills](https://github.com/sidwebworks/nit/tree/v1.22.0/crates/nit-ai/src/skills)
for Codex and Claude Code from the same pinned source. Keep scheduled tool
updates working when the project and global lockfiles use different formats.

## Starting point

Both lockfiles used format 5. In a temporary home, mise 2026.12.15 added the
five skills to a copy of the global configuration. It wrote format 6 and
preserved every tool entry. The skills resolved to nit v1.22.0 at commit
`29eb672485fcf0db54c5e6e886e05db91c50527c`.

The [update planner](../../.github/scripts/mise_lock_plan.rb) validates the
tool records it reads and ignores the lockfile version. Its original snapshots
contained only tools, so changes to skill pins could go undetected.
The [updater](../../.github/scripts/update-mise-tools.sh)
stages files before publishing them, so it can reject unexpected skill
changes before they reach the checkout.

## Decisions

- Keep tool validation independent of the lockfile version. Let mise
  generate the global lockfile. Leave the project lockfile unchanged.
- Pin each skill to the installed nit release, initially `v1.22.0`. Keep
  the executable on its current 1.x request and seven-day release policy.
  Review skill updates explicitly when nit changes. The scheduled tool
  updater must preserve the complete skill records, even when it bumps nit.
  This allows the skill versions to lag the executable until reviewed.
- Use the existing global skill directories for both agents. Keep one copy
  of each skill under mise. Preserve unrelated skills and report any
  conflicting user-managed path before installing.

## Implementation and checks

- [x] **Verify mise compatibility.** Test the declared minimum 2026.12.4
  and the working version 2026.12.15 in isolated homes. Check format 6
  reads, locked installation, global skill sync and the CI safe-mode update
  path. If required, raise the minimum for affected consumers to the
  lowest verified working version. Check bootstrap and CI select it before
  reading the new lockfile.
- [x] **Cover the updater first.** Extend
  [the integration tests](../../test/integration/mise_tools_test.go)
  with real format 6 records alongside format 5 fixtures. Exercise mixed
  scopes, a no-op run, a backend switch, a nit bump and an unrelated tool
  bump. Verify only tools appear in the report. Require a failure with
  unchanged checkout files for a skill added,
  removed or modified during an update.
- [x] **Update the planner and publication checks.** Keep tool validation,
  version selection and rollback protection intact. Compare parsed skill
  records before backend changes, after migration and before publication
  in both scopes. Include source, path, ref, commit, checksum and any other
  fields. Verify all updater tests pass, including a second identical run.
- [x] **Declare the five global skills.** In
  [the global configuration](../../files/home/.config/mise/config.toml),
  add one `[skills.<name>]` entry per skill with source
  `github:sidwebworks/nit`, path `crates/nit-ai/src/skills/<name>` and
  the approved release tag. Include `nit-review-pr`, `nit-what-breaks`,
  `nit-ci-to-diff`, `nit-library-source` and `nit-pr-body`. Generate the
  [global lockfile](../../files/home/.config/mise/mise.lock) in isolation.
  Check the five commits and checksums. Reject unrelated tool, platform,
  sidecar or project lockfile changes. Keep locked mode enabled in config.
- [x] **Verify bootstrap twice.** After the locked tools install, check
  whether [setup](../../bin/setup.sh) needs an explicit
  `mise skills sync --global`. Global auto-sync is currently off. Add the
  sync only if required. Extend [the disposable bootstrap test](../../test/integration/bootstrap_test.go)
  to read each `SKILL.md` through both directories, plus `structure.md`
  and the two `examples.md` files. Verify the second run leaves the links
  usable, existing skills intact and tracked locks unchanged.
- [x] **Verify end to end.** Run `mise run lint`, `mise run test:integration`
  and `MISE_LOCK_DRY_RUN=1 bash .github/scripts/update-mise-tools.sh` in
  an isolated checkout. Run machine-changing bootstrap checks only on a
  disposable runner. After approval and rollout, confirm both agents
  discover the five skills in fresh sessions.

## Verification results

- Mise 2026.12.4 and 2026.12.15 both installed the locked release and
  synced skills in separate temporary homes. The minimum version stays
  unchanged. The project lockfile stays at format 5.
- The tools phase fetched the skills. Both [bootstrap](../../bin/bootstrap)
  and setup now explicitly sync them. Repeating the mise bootstrap steps
  preserved existing skills and lockfiles. Both agents listed all five
  skills on startup. All eight files resolved through both directories.
- The integration suite and the scheduled updater dry run passed. The
  local suite skipped the full machine bootstrap. Its CI test now checks
  the five skills, their reference files and the existing Executor skill
  after each run.

## Completion and recovery

The change is complete when a clean bootstrap supplies both agents with all
five skills and scheduled tool updates preserve those pins. Keep the updater
compatibility change independently reversible. To withdraw the skills,
restore the previous global declaration and lockfile together, then unlink
only the five verified mise-managed links. Keep the version-independent
planner check in place.

## Out of scope

Executor integration, T3 Code MCP settings, changing review instructions,
automatic skill upgrades, unrelated tool updates and a permanent release-age
exception are outside this plan.
