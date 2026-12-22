# NeetoPlanner CLI

A command-line interface for NeetoPlanner. Manage projects, sections and tasks, and set per-workspace defaults.

> **Status:** `login`, `logout`, `whoami`, `doctor`, `version`, `commands`,
> `completion` and `setup` work. `projects list`, `sections list`, `sections show`,
> `sections create`, `tasks list/show/create/update/done`,
> `messages list/show/create/update`, `messages comments list/create`, and
> `activities list` use the external API.

## Command reference

```
neetoplanner projects list
neetoplanner activities list [--project <sid> ...] [--member-email <email> ...]
neetoplanner sections list [--project <p>]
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

The `tasks` commands replace the earlier `todos` commands, following NeetoPlanner's
rename of todos to tasks. Scripts that call `neetoplanner todos ...` need to use
`neetoplanner tasks ...` instead.

The `sections` commands replace the earlier `lists` commands, following
NeetoPlanner's rename of lists to sections. Scripts that call
`neetoplanner lists ...` need to use `neetoplanner sections ...` instead, and
`tasks create --list` is now `tasks create --section`.

`sections create` adds a section (board column) to an active project and returns its
SID and name. Duplicate names are allowed. Each successful call, including a retry,
creates another section. Use the returned SID with `tasks create --section`.

`messages` covers a project's message boards, whose messages people may call
write-ups. `messages create` posts on the project's oldest board unless `--board`
names another, and notifies project members. Retries post duplicates. `--body`
and `--body-file` (`-` for standard input) take HTML. On `messages update` the new
body replaces the whole body and needs `--updated-at`, the `updated_at` of the copy
you edited, from `messages show`. If the message changed since, the update fails;
show it again and redo the edit. Only the author and project admins can update a
message.

`--project` accepts a project SID. Commands resolve it in this order:
the `--project` flag, then `NEETOPLANNER_PROJECT`, then the default saved per
subdomain by `neetoplanner config set default-project`.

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

<!-- neeto-cli-commons:installation:start -->
## Installation

### macOS / Linux

**Homebrew (recommended on macOS):**

```bash
brew install neetozone/tap/neetoplanner
```

**Shell script:**

```bash
curl -fsSL https://neeto-downloads.s3.amazonaws.com/cli/NeetoPlanner/latest/install.sh | sh
```

This verifies the download's SHA-256 checksum against the published `SHA256SUMS`,
then installs to `/usr/local/bin` (may prompt for sudo). Set `NEETOPLANNER_INSTALL_DIR`
to a directory you own to install without sudo.

### Windows

**PowerShell:**

```powershell
irm https://neeto-downloads.s3.amazonaws.com/cli/NeetoPlanner/latest/install.ps1 | iex
```

**Command Prompt (CMD):**

```cmd
curl -fsSL https://neeto-downloads.s3.amazonaws.com/cli/NeetoPlanner/latest/install.cmd -o install.cmd && install.cmd
```

Both verify the download's SHA-256 checksum before installing to
`%LOCALAPPDATA%\Programs\neetoplanner` and adding it to your user PATH. Set
`NEETOPLANNER_INSTALL_DIR` to install somewhere else.
<!-- neeto-cli-commons:installation:end -->

<!-- neeto-cli-commons:verify-installation:start -->
### Verify installation

```bash
neetoplanner --help
```
<!-- neeto-cli-commons:verify-installation:end -->

<!-- neeto-cli-commons:ai-coding-assistants:start -->
## AI coding assistants

```bash
neetoplanner setup claude      # Register plugin with Claude Code
neetoplanner setup cursor      # Write .cursor/rules/neetoplanner.mdc
neetoplanner setup windsurf    # Write .windsurf/rules/neetoplanner.md
neetoplanner setup copilot     # Add a NeetoPlanner section to .github/copilot-instructions.md
neetoplanner setup gemini      # Add a NeetoPlanner section to GEMINI.md
neetoplanner setup codex       # Add a NeetoPlanner section to AGENTS.md
```

Every command except `setup claude` writes into the current project directory, so
run these commands from the root of the project the assistant works in. Re-run
them after every upgrade: `setup cursor` and `setup windsurf` overwrite their rule
file, while `setup copilot`, `setup gemini` and `setup codex` keep the existing
content of their file and replace only the NeetoPlanner section instead of adding a
duplicate.
<!-- neeto-cli-commons:ai-coding-assistants:end -->

<!-- neeto-cli-commons:prerequisites:start -->
## Prerequisites (development)

- [Go](https://go.dev/dl/) 1.27.5+
- Access to a NeetoPlanner organization
<!-- neeto-cli-commons:prerequisites:end -->

## Development

```bash
git clone https://github.com/neetozone/neeto-planner-cli.git
cd neeto-planner-cli
bin/setup
```

This installs Go dependencies, golangci-lint, configures git hooks, and builds the binary.

<!-- neeto-cli-commons:make-targets:start -->
### Make targets

```bash
make build          # Builds ./neetoplanner
make test           # Run tests
make lint           # golangci-lint
make fmt            # gofmt -w
make vet            # go vet
make check          # fmt + vet + test
make install        # Installs to /usr/local/bin
make clean          # Remove built binary
```
<!-- neeto-cli-commons:make-targets:end -->

### Pointing to a local or staging server

Set `NEETOPLANNER_BASE_URL` to override the default `https://<subdomain>.neetoplanner.com`:

```bash
export NEETOPLANNER_BASE_URL=http://spinkart.lvh.me:8830
neetoplanner login --subdomain spinkart
```

<!-- neeto-cli-commons:global-flags:start -->
## Global flags

Every command accepts:

| Flag | Description |
|---|---|
| `--subdomain <name>` | Which logged-in subdomain to use (required when multiple are logged in). |
| `--json` | Force JSON envelope output. |
| `--quiet` | Emit raw data only. Action commands print just the identifier; `delete` prints `success`. |
| `--toon` | TOON (Token-Optimized Output Notation) — compact format for LLMs. |
| `--verbose` | Expand every field of a record instead of a table. |

Commands refuse to run when a newer version has been released; run `neetoplanner update` to upgrade. Set `NEETO_SKIP_VERSION_CHECK=1` to bypass the check.
<!-- neeto-cli-commons:global-flags:end -->

## Adding product-specific commands

See [`docs/adding-commands.md`](docs/adding-commands.md) for the step-by-step
workflow for adding new resource commands that use the built-in auth, HTTP
client, and output helpers.

Quick API wrapper reference: [`docs/api-wrapper-reference.md`](docs/api-wrapper-reference.md).

<!-- neeto-cli-commons:release:start -->
## Release

Releases are cut by the CI pipeline defined in `.neetoci/release.yml`.

Merging a PR with a `major`, `minor`, or `patch` label to `main` triggers the shared release script from `neeto-cli-commons`. The script:

* Bumps and tags `VERSION`
* Runs GoReleaser
* Uploads artifacts to `s3://neeto-downloads/cli/NeetoPlanner/`
* Updates the Homebrew tap (`neetozone/tap`)
* Pushes the version bump commit to `main`
<!-- neeto-cli-commons:release:end -->
