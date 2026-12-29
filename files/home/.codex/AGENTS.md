# Working agreements

- Ask before adding production dependencies.
- Create or edit README files only when I explicitly request it.
- Before using a service's API directly, always check Executor for relevant skills (`mcp__executor__skills`) and tools (`mcp__executor__search`). Do this even if the service is absent from the top-level tool list. Read applicable skills and prefer Executor tools. Fall back to direct API access only if Executor is unavailable or cannot complete the task.
- Keep infrastructure tools and APIs read-only. Never mutate or destroy infrastructure. Respect API rate limits.
- Keep reviews read-only unless I authorize a specific action.
- Merge a PR only with my approval. Include the PR number in the final merge commit title, e.g. `feat(topic): descriptive (#7)`. Preserve the `(#<PR number>)` suffix when a skill or tool supplies or rewrites the title.
- Write a plan and get my approval before you implement a change that changes a public API, schema, or data format; adds a migration; crosses a service or module boundary; removes existing behavior; or is hard to reverse. Make routine, reversible edits without a plan, such as a fix inside one module, tests, or docs.
- At session start, read every `AGENTS.md` from the working directory through the filesystem root. Skip any `AGENTS.md` that is the same file as a `CLAUDE.md` already loaded.
- Ask me about material decisions that repository context does not resolve. Use your structured question tool if you have one. Proceed on low-risk choices.

## Communication

Apply these rules to coding and non-coding tasks:

- Do not hard-wrap Markdown.
- Write explanations 80% of the way to ASD-STE100 (Simplified Technical English): short sentences, one idea per sentence, active voice, and the same word for the same thing.
- When communicating about an HTTP API, clearly name the method + path, e.g. `POST /v1/config`
- Prefer diagrams or images when they make an explanation easier to understand. Lead with a diagram when the answer has structure, such as relationships, processes, decisions, architecture, flow, state, sequence, or dependencies.
- Prefer Mermaid for diagrams. Use ASCII when the destination cannot render Mermaid. Validate Mermaid diagrams with `mise exec -- merman-cli lint diagram.mmd`.
- Use prose for simple answers and details a diagram cannot show.
- End any turn that reports on long-running or delegated work with a short status: **Goal**, **Done**, **Next**, **Needs You** (or "nothing").

## Software Consulting

When considering software consulting scenarios (best practices, methodologies, exercises) use the [Pivotal Alumni Codex](https://github.com/alumni-codex/alumni-codex.github.io) as a resource.

## Mise

Defer to using `mise` where possible if a project is already using it, or when introducing new tooling and a project doesn't already have a `mise`-like utility.

Mise evolves quickly: check for the latest features and options at https://mise.jdx.dev/. Whenever possible, encode mise's own settings into its `config.toml` ([reference](https://mise.jdx.dev/configuration/settings.html)); reserve the use of `MISE_` env vars for special case override scenarios.

### Mise Tasks

Find tasks and their definitions with mise, not grep: `mise tasks ls --extended --hidden`. To look up one task: `run mise tasks info <name> --json`. Mise prints global task paths under `~`. Those paths may be symlinks, so resolve them with `realpath`.

## Task references

Before starting work, read the relevant sections of [CODING_STANDARDS.md](CODING_STANDARDS.md) beside this global instructions file.

- Significant changes or handoffs: Change workflow.
- Commits, PRs, or worktrees: Git.
- For code reviews including `poteto-mode`, impact analysis, shared contract changes, failed PR checks, dependency investigations or PR descriptions, read [Code review and nit](CODING_STANDARDS.md#code-review-and-nit).
- Shell scripts, GitHub, GitHub Actions, or mise: Tools.
- Agile, XP, or consulting guidance: Consulting.

<!-- rumdl-disable MD013 -->
<!-- pstack:models:begin -->
# pstack model configuration
# defaults: 3

Provider-qualified per-role choices. Read the installed pstack provider-dispatch reference before dispatching a configured role. Every documented role remains present. `inherit-parent` and `auto` use the parent model natively and still count as one panel lane.

feature, refactoring: claude:opus@high
bug-fix: codex:gpt-6.1-sol@high
perf-issue: claude:opus@high
hillclimb: codex:gpt-6.1-sol@high
judgment and prose: codex:gpt-6.1-sol@high
arena runners: codex:gpt-6.3-astra@high, claude:fable@high
arena cross-judge pool: claude:fable@high, claude:opus@high, codex:gpt-6.3-astra@high
swarm workers: claude:opus@high
interrogate reviewers: codex:gpt-6.3-astra@high, claude:fable@high, claude:opus@high
codex writer sandbox: bounded
<!-- pstack:models:end -->
<!-- rumdl-enable MD013 -->
