# Coding standards

## Change workflow

### Plan lifecycle

1. `docs/plans/README.md` is the index: one row per project with its state and a link to its plan file or PR comment. AGENTS.md itself holds no project state.
2. Read your project's row before building. Build only from a plan that row links. If there is no approved plan, write one and stop for my approval.
3. A plan holds: the goal, the end point, how to verify the change, the decisions a builder needs, tasks as checkboxes (each with its own check), and what is out of scope.
4. Tick a task's checkbox only after its review is clean. The checkboxes are the ledger: a new session resumes from the plan alone.
5. Once a PR is created (draft or otherwise):
   1. Put the complete plan and current checklist in a separate PR comment titled `Plan: <Plan Title>`.
   2. Read the saved comment to confirm that both are present. Add a link to this comment in the PR description.
   3. The Plan comment in the PR is now the source of truth: replace the entry in `docs/plans/README.md` with a link to the PR comment, delete the local doc, and commit and push to the PR if necessary.

## Git

Use Conventional Commits 1.0.0. Limit titles to 50 characters and wrap bodies at 72 characters. Explain what changed and why in the body.

Keep the main PR description concise. For planned changes, follow the Plan lifecycle in Change workflow.

You may create worktrees under `~/src/worktrees/<repo>/YYYYMMDD-<topic>`. Report the exact path when creating one.

## Code review and nit

Use nit MCP alongside pstack. If nit is unavailable, say so and continue with the usual workflow.

- For PR reviews, use `nit-review-pr` even in `poteto-mode`. Apply relevant pstack principles and review skills.
- For impact analysis or shared contract changes, use `nit-what-breaks`.
- For failed PR checks, use `nit-ci-to-diff`.
- For dependency behavior, use `nit-library-source`.
- For PR descriptions, use `nit-pr-body` and follow the repository's template and writing conventions.

Confirm the repository, worktree and revision before reviewing code. Prefer nit for code navigation. Use Git, local files and tests to verify findings or fill gaps in nit's coverage.

For PR and branch reviews, include an "Open in nit" link in the review summary. Get the URL from `nit status` and verify that it matches the repository and branch under review.

Verify each finding independently. Report each issue once, most severe first.

## Tools

Use these tools when available:

- Shell scripts: `shellcheck`.
- GitHub: `gh`.
- GitHub Actions: `jactionlint`.
- mise: Keep persistent settings in `config.toml`. Use `MISE_*` for temporary overrides. List hidden tasks with `mise tasks ls --extended --hidden`. Resolve global task symlinks with `realpath`.
