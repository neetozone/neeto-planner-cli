---
name: neetoplanner
description: >
  Manage NeetoPlanner from the command line.
  Use when the user asks about operations exposed by the NeetoPlanner CLI.
---

## Prerequisites

Run `neetoplanner doctor` to check authentication and connectivity.
If not authenticated, run `neetoplanner login`.

## Authentication & multi-subdomain

Credentials for every logged-in subdomain are stored together in
`~/.config/neetoplanner/auth.json`. A command that talks to the API picks which
subdomain to use by these rules:

- 0 subdomains authenticated → every credential-using command errors with
  "Not authenticated. Run 'neetoplanner login' to authenticate.".
- 1 subdomain authenticated → that one is the implicit default; `--subdomain`
  may be omitted.
- 2+ subdomains authenticated → **`--subdomain <name>` is required** on every
  credential-using command, including `doctor`. The error lists every
  authenticated subdomain so the agent can offer a choice.

`login` / `logout` / `whoami` have dedicated behavior:

| Command | Behavior |
|---|---|
| `neetoplanner login --subdomain <name>` | Adds or refreshes the entry for `<name>`. No flag → prompts for the subdomain. |
| `neetoplanner logout --subdomain <name>` | Removes that one entry. |
| `neetoplanner logout --all` | Removes every entry. |
| `neetoplanner logout` (no flag) | Removes the only entry if exactly one is logged in; errors if multiple. |
| `neetoplanner whoami` | Lists every logged-in account. Marks the entry `(default)` when exactly one. |
| `neetoplanner whoami --subdomain <name>` | Shows just that one. |

## Global flags (persistent on every command)

| Flag | Purpose |
|---|---|
| `--subdomain <name>` | Select which logged-in subdomain the command targets. Required when multiple are logged in. |
| `--json` | Force JSON envelope output even on a TTY. |
| `--quiet` | Emit only the raw payload — no envelope, no breadcrumbs. For action commands (create/update), emits just the resource identifier; `delete` emits `success`. Designed for scripting. |
| `--toon` | Emit TOON (Token Optimized Output Notation). Preferred for feeding list/show output back to an LLM; ~30–60% fewer tokens than JSON. |

Precedence if multiple are set: `--toon` > `--quiet` > `--json` > pretty.

## Output modes & response envelope

**Pretty (default on a TTY)** — tables for arrays, key-value for objects,
breadcrumbs appended. Not intended for machine consumption.

**JSON envelope** (non-TTY, or `--json`):
```json
{
  "data": <resource body>,
  "breadcrumbs": [{ "label": "List", "command": "neetoplanner <resource> list" }],
  "pagination": {
    "current_page_number": 1,
    "total_pages": 10,
    "total_records": 250
  }
}
```
`breadcrumbs` is omitted when empty. `pagination` is present only for list
commands.

**Quiet** (`--quiet`) — `data` contents only, no envelope. For action
commands `PrintQuiet` unwraps a single-key wrapper and prints the first of
`sid` / `id` / `name`. For `delete` it prints `success`.

**TOON** (`--toon`) — same data as JSON, re-encoded into TOON. Shape is
equivalent but whitespace/keys are compressed. Parse by re-reading keys as
you would JSON.

### Pagination

List commands accept `--page` (1-indexed) and `--page-size` (max 100).
The envelope's `pagination` field always exposes:
`current_page_number`, `total_pages`, `total_records`. Agents should loop
by incrementing `--page` until `current_page_number == total_pages`.

## Discovery

The full, always-accurate command tree (including any flags added after
this skill was built) is available as JSON:

```bash
neetoplanner commands
```

Each catalog entry has `command`, `description`, optional `flags` (with
`name`, `type`, `default`, `description`, `required`), and `subcommands`.
Use this whenever a user asks about a flag or command not covered below.

## Diagnostics & IDE setup

| Command | Purpose |
|---|---|
| `doctor` | Auth check + API reachability + version. Uses `--subdomain` when multiple are logged in. |
| `version` | Print CLI version / commit / build date. |
| `update` | Update the CLI to the latest version (auto-detects brew / shell / PowerShell install). |
| `commands` | Emit the full command/flag catalog as JSON. |
| `setup claude` | Install NeetoPlanner plugin into Claude Code (`plugin.json`, hooks, this SKILL.md). |
| `setup cursor` / `windsurf` / `copilot` / `gemini` / `codex` | Write NeetoPlanner rule files into the current project directory; re-run after an upgrade to refresh them. |

## Environment variable override

Set `NEETOPLANNER_BASE_URL` to point the CLI at a staging or local server:

```bash
export NEETOPLANNER_BASE_URL=http://acme.lvh.me:8980
neetoplanner login --subdomain acme
```

## Error surface

Every command exits non-zero on failure and writes a single-line message to
stderr. Common errors the agent should expect:

- `Not authenticated. Run 'neetoplanner login' to authenticate.` — empty credential store.
- `Multiple subdomains authenticated (acme, beta); specify --subdomain.` — pick one.
- `Not authenticated for "foo". Authenticated subdomains: acme, beta.` — bad `--subdomain`.
- `required flag(s) "xxx" not set` (from cobra) — missing required flag.
- API errors come through with the server's message body; inspect the
  JSON envelope (or the `--quiet` payload) for `error` / `errors` / `notice`
  keys and any suggestions the API returns.

## Product-specific commands

`projects list`, `sections list`, `sections show`, `sections create`,
`tasks list`, `tasks show`, `tasks create`, `tasks update`, `tasks done`,
`messages list`, `messages show`, `messages create`, `messages update`,
`messages comments list`, `messages comments create`, and `activities list`
call the API. `config set default-project` only changes the local per-subdomain
config.

```
neetoplanner projects list
neetoplanner activities list [--project <sid> ...] [--member-email <email> ...]
neetoplanner sections list [--project <p>]
neetoplanner sections show <sid> [--project <p>]
neetoplanner sections create "Backlog" [--project <p>]
neetoplanner tasks list [--project <p>]
neetoplanner tasks show <id>
neetoplanner tasks create "Ship it" [--project <p>] [--section <s>]
neetoplanner tasks update <id> [--title ...]
neetoplanner tasks done <id>
neetoplanner messages list [--project <p>] [--board <b>]
neetoplanner messages show <sid>
neetoplanner messages create "Release notes" --body-file notes.html [--board <b>]
neetoplanner messages update <sid> [--title ...] [--body ... --updated-at <t>]
neetoplanner messages comments list <message-sid>
neetoplanner messages comments create <message-sid> "Great work"
neetoplanner config set default-project <p>
```

`sections create` adds a section (board column) to an active project. Duplicate
names are allowed. Each successful call, including a retry, creates another
section. Use the returned SID with `tasks create --section`; `--quiet` prints
only that SID.

`messages` covers a project's message boards, whose messages people may call
write-ups. `messages create` posts on the project's oldest board unless `--board`
names another, and notifies project members. Retries post duplicates. `--body`
and `--body-file` (`-` for standard input) take HTML. On `messages update` the new
body replaces the whole body and needs `--updated-at`, the `updated_at` of the copy
you edited, from `messages show`. If the message changed since, the update fails;
show it again and redo the edit. Only the author and project admins can update a
message.

`--project` takes a project SID, resolved as: `--project` flag, then
`NEETOPLANNER_PROJECT`, then the per-subdomain default from
`neetoplanner config set default-project`.

### Activities

`activities list` is read-only and uses your signed-in CLI session. Run
`neetoplanner login` first; if signed in to more than one workspace, pass
`--subdomain <name>`. Workspace API keys are not accepted. Omit `--project`
for the workspace feed: this command ignores `NEETOPLANNER_PROJECT` and the
saved default project. Repeat `--project` or `--member-email` to match any
of the given project SIDs or actor emails, respectively. `--involving-me`
limits results to tasks you created, are assigned to, or actively follow,
plus events that assigned you to a task.

Use `--from` and `--to` with `YYYY-MM-DD` dates in your profile time zone or
with exact ISO 8601 timestamps that include `Z` or an offset. Do not mix
formats. A `--to` date includes the whole day in your profile time zone.
For timestamps, `--from` is inclusive and `--to` is exclusive. Paginate with
`--page` and `--page-size`; the API caps pages at 100 entries.

`--kind all` (the default) lists general activity. `mentions` and `reactions`
default to unread; `completed` means read mentions and reactions, not
completed tasks. Use `--status read` or `--status unread` to select read
state. Use `--kind mentions --status any` for both read and unread mentions;
`any` is only for mentions and `completed` cannot be combined with `unread`.
Clicking an item without noting it does not make it read. With `--task
<numeric-handle>`, pass exactly one explicit `--project` and omit `--kind`
or use `--kind all` to see task-page history. Task renames appear in that
history, not in the workspace feed.

The default terminal table shows the time (UTC), actor, action, and task
handle and name or message title. Use `--verbose` in the terminal or `--json`
for the change details the API returns, including authorized comment links,
linked PRs and trashed tasks.
JSON and TOON retain pagination metadata, including `page_size_capped`
when the requested size was reduced. `total_count` and `page` are aliases
for `total_records` and `current_page_number`.

```bash
neetoplanner activities list --kind mentions --status any
neetoplanner activities list --involving-me \
  --from 2026-03-08T12:00:00-04:00 --to 2026-03-08T17:00:00Z --json
neetoplanner activities list --project <project-sid> --task 42 --status unread --verbose
```

Run `neetoplanner commands` for the current machine-readable catalog.
