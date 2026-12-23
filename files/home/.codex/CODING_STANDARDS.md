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

Use Conventional Commits 1.0.0. Limit titles to 50 characters and wrap
bodies at 72 characters. Explain what changed and why in the body.

Keep the main PR description concise. For planned changes, follow the
Plan lifecycle in Change workflow.

You may create worktrees under `~/src/worktrees/<repo>/YYYYMMDD-<topic>`.
Report the exact path when creating one.

## Tools

Use these tools when available:

- Shell scripts: `shellcheck`.
- GitHub: `gh`.
- GitHub Actions: `jactionlint`.
- mise: consult https://mise.jdx.dev/ for current documentation.
