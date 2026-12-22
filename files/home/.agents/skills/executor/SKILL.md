---
name: executor
description: Browse live Executor skills, tools, and accounts or use an app skill for a task.
disable-model-invocation: true
argument-hint: "[skills [app] | tools <app> | accounts | <app>/<skill> [task]]"
---

# Executor

Read the text after `$executor` (Codex) or `/executor` (Claude Code).
Use the connected Executor MCP server. The examples below use its short tool names.

## Browse

- **No arguments or `skills`** — Call `skills({})`. Group the results by app slug.
  Show each `app/skill` with a short description.
- **`skills <app>`** — Call `skills({app})` for that slug. Show the same fields.
- **`tools <app>`** — Call `search({namespace: app, limit: 100})`. Group exact
  tool paths by router and summarize each tool. List tools without calling them.
- **`accounts`** — Call `search({limit: 100})`. Collect the account labels from
  `namespaces` across all pages. Group by app and remove duplicates. Omit IDs
  and credentials. These are linked accounts visible to this connection.

For search, pass each non-null `next` object as the entire next search input.
Report any relevant `unavailableApps` by name so a partial list is clear.
For an unknown name, show nearby matches from the live catalog.

## Use an app skill

For `<app>/<skill> [task]`, split the first word at the slash. Keep the rest as the task.
For example, `honeycomb/tools-mcp List the boards in Alamo Drafthouse prod`.

1. Read `skills({app, name})` for that exact pair. For Honeycomb, read
   `honeycomb-executor` first if present. Read supporting files as needed with
   `skills({app, name, version, revision, file})` using the returned version,
   revision and file paths. If the revision changes, reload the skill.
2. If the task is empty, summarize the skill and give an example invocation.
   Otherwise follow its instructions within the user's request and workspace rules.
3. Find tools with `search({namespace: app, query})`. Check their inputs with
   `describe({paths})`. Use the account matching the task. Ask if ambiguous.
   Call `call({calls: {path, input}})` with the exact path and input shape.
4. If a call pauses, present the request and wait for the user. Use `resume`
   with their decision and the original request ID. Never repeat a paused call.
   Check both the call status and the app result before reporting success.
