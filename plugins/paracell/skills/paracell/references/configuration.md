# Paracell Configuration Reference

Read this reference when selecting a template, creating or editing `paracell.yaml`, choosing branch behavior, or diagnosing a dispatch failure.

## Commands

| Command | Purpose | Important constraint |
| --- | --- | --- |
| `paracell` | Enter the project root tmux session | Run from the project or with `PARACELL_ROOT` set |
| `paracell init` | Create `paracell.yaml`, initialize `.paracell/state.db`, and add the Claude Code status hooks to `.claude/settings.json` | Keeps an existing configuration unchanged; the hooks are added even when `paracell.yaml` exists, and only when missing |
| `paracell fork <ticket-id> --template <name> [--prefix <name>] [--command <text>]` | Create and start a cell without a development ticket | Options may appear in any order |
| `paracell queue <ticket-id> --title <title> --template <name> [--prefix <name>] [--command <text>]` | Read the files the cell will change from `.paracell/plans/<ticket-id>.paths` in the workspace and register the development ticket (waiting), its plan, and its queue entry in one transaction; it does not start the cell (`paracell start` does) | `--title` is required; its whitespace is collapsed and it must not be empty or contain control or format characters; when anything is rejected nothing is registered; the file has one `modify <path>` (existing file, deletions included) or `create <path>` (new file) per line, kind and path separated by spaces, at least one; blank lines and `#` lines are skipped; a missing file, a file without declarations, or a line with another kind or no path fails with the file path and line number and queues nothing; Paracell only reads the file and never creates or removes it; workspace-relative file paths only, no absolute path, `..`, trailing `/`, or glob; prints `ready <id> (paracell start <id> starts it)` or `waiting <id> for <ids>`; running it again with the same title, template, prefix, command, and declared paths changes nothing and prints the same result, so a retried call is safe; the same ticket with any of them different is still rejected |
| `paracell planned [prefix]` | List the paths declared by the plans of the registered tickets (`KIND`, `PATH`, `ISSUE`, `TITLE`) | `prefix` filters by path prefix; read-only |
| `paracell dequeue <ticket-id>` | Remove a ticket that has not started (no cell) together with its plan and queue entry | Succeeds without changes when the ticket does not exist; fails for a started ticket (use `done` / `abandon`) and for a ticket whose created files a later plan modifies; that error names the dependent issues |
| `paracell start <ticket-id> [--headless]` | Start one queued ticket: when no earlier overlapping plan remains, create its cell from the queue entry and print `started <id>`; with `--headless`, create only the worktrees, the cell directory, and the containers, without the tmux session and its windows, for an agent that runs without a terminal (such as `claude -p`) | The only command that starts queued tickets; the caller decides which ticket starts when; refuses a ticket that waits and names the issues it waits for; prints `already started <id>` and changes nothing when the ticket has a cell, so a retried call is safe; fails for a ticket that is not queued; never reads PRs and never cleans; without `--headless` it creates the tmux session as before; a headless cell works with `ls`, `done`, `abandon`, and `clean`, which skip the missing session, and entering it (`view`) fails with `cell <cell> has no workspace because its workspace driver is headless` |
| `paracell view` | Open the cell/template TUI | Interactive |
| `paracell ls` | List cells with the title of their ticket (shortened when long; the cell name for a cell without a ticket), the creation status, and the agent status, then the tickets that have not started with their titles and whom they wait for | Use before dispatch to avoid duplicates; read-only |
| `paracell pending` | Set the current cell to pending | Requires `PARACELL_CELL` |
| `paracell ready` | Set the current cell to ready and optionally notify | Requires `PARACELL_CELL` |
| `paracell done <ticket-id>` | Finish a ticket in one step: clean its cell like `paracell clean` (worktrees, cell directory, session, containers), delete the ticket, and release its plan without checks (the released tickets can then be started with `paracell start`) | Works outside a cell; succeeds without changes when the ticket does not exist, so a retried call is safe; a failed clean leaves the ticket and plan so it can be retried |
| `paracell abandon <ticket-id>` | Delete a started ticket and withdraw its plan, keeping its cell for `paracell clean` (the released tickets can then be started with `paracell start`) | Works outside a cell; succeeds without changes when the ticket does not exist; refuses a ticket that has not started (use `dequeue`) and a ticket whose created files a later plan modifies, naming the dependent issues |
| `paracell clean <cell> [--force]` | Remove managed cell resources | Potentially destructive; removes the cell whatever its ticket; the ticket and plan stay (use `done` to finish a ticket) |
| `paracell exit` | Detach the current tmux client | Intended for managed sessions |
| `paracell version` | Print build version information | Safe inspection command |

## Configuration Shape

```yaml
project:
  name: my-project
providers:
  source: git
  container: docker
  workspace: tmux
  notifications: tmux
prefixes:
  feat: feat/
  fix: fix/
workspace:
  copy:
    - .claude/
    - .env.local
templates:
  feat:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: agent
            command: 'claude "{{.Command}}"'
    targets:
      repository:
        source:
          path: .
          base: main
        containers:
          app:
            environment:
              APP_ENV: "{{.Project}}-{{.Name}}"
            files:
              /app/config/local.yml: config/local.yml
    dependencies:
      - db
```

Unknown keys are rejected while loading. A template accepts only `commanderCell`, `targets`, and `dependencies`; `commanderCell` accepts `name` and `workspace` (required); a target accepts `source` and `containers`; the top-level `workspace` accepts only `copy`.

`providers.source` is required and supports only `git`. `providers.workspace` supports only `tmux`. `providers.container` is `none` (default when omitted) or `docker`. `providers.notifications` is `tmux`, `terminal-notifier` (macOS desktop only), or `none` / omission to disable. The Homebrew Cask depends on the `terminal-notifier` Formula. Ready notifications do not provide a click action to enter a cell or workspace; execution failures are returned as notification errors. Paracell does not push, open PRs, or follow reviews: the agent in the cell pushes and opens its PR itself (see the `paracell-implement` skill). A `providers.review` key left from an older configuration is ignored.

A fresh `paracell init` creates one starter template named `self` for the `repository` target (it duplicates this repository as one worktree) and an `agent` window running `claude "{{.Command}}"`, so `fork --command <text>` starts claude with that instruction. Its default branch-prefix keys are `feat`, `update`, and `fix`; they apply to every project that does not set `prefixes`, and a prefix written in `paracell.yaml` takes precedence. Rename or add templates to represent the targets used by the project; prefix keys are not template names unless the project independently chooses matching names.

### Templates Without Targets

A template may omit `targets` (and `dependencies`) and define only `commanderCell`, for work such as requirements definition that only reads code and writes tickets or documents:

```yaml
templates:
  requirements:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: claude
            command: claude "{{.Command}}"
```

- Create it with `paracell fork <ticket-id> --template requirements`; `clean`, `pending` / `ready`, and the TUI work as for any other cell.
- No worktree, branch, container, or cell directory is created, and `workspace.copy` is not applied. Only the tmux session is created, and its windows start in the project root (the directory containing `paracell.yaml`).
- The same applies to any template without a source-backed target (for example, one whose targets only have `containers`).
- Cells with at least one source-backed target start their windows in the cell directory `.paracell/cells/<cell>/`.
- Caution: the project root is shared with other cells and with local work, so file edits made in this kind of cell can overwrite each other.

## Claude Code Status Hooks

`paracell init` adds two hooks to `.claude/settings.json` in the same directory as `paracell.yaml`, whether or not `paracell.yaml` already exists. Claude inside a cell then sets the cell to `pending` when it starts on a prompt and to `ready` when it finishes its response.

| Claude Code event | Command |
| --- | --- |
| `UserPromptSubmit` | `[ -z "$PARACELL_CELL" ] \|\| paracell pending` |
| `Stop` | `[ -z "$PARACELL_CELL" ] \|\| paracell ready` |

- Existing content (`permissions`, `env`, other events and hooks) and key order are kept; each hook is appended to its event's array, and a rewrite normalizes the indent to 2 spaces.
- A hook whose command is already present for that event is not added again. Rerunning `paracell init` does not rewrite the file.
- Invalid JSON, or a `hooks` or event value of an unexpected type, fails with an error and leaves the file unchanged.
- Outside a cell (`PARACELL_CELL` empty) the hooks do nothing and exit 0.
- Only the project's `.claude/settings.json` is written; `~/.claude` and `.claude/settings.local.json` are not touched, and hooks are never removed or updated.

## Template Selection Fields

- `prefixes`: optional map from a key to a branch-name prefix. Keys and values control branch naming only; they do not select templates. Pass `--prefix <key>` when the configured prefix key for the intended branch naming is known and should be used, regardless of which template was selected. Omit `--prefix` only when the CLI's default `feat` branch prefix is intended. Never derive the prefix from a template key.
- Template key: identifies a configured template. A template without a `targets` entry has no worktree and is not compatible with work that changes repository files. To select by target, match explicitly requested target names against the names under each compatible template's `targets` map by exact equality; do not compare target names to template keys. With one requested target, a candidate must contain that target entry. With several, a candidate must contain all of them. Choose the lexicographically smallest matching template key (case-sensitive byte order); if none match or no target is named, choose the lexicographically smallest compatible template key overall. Do not infer a match from a task kind, prefix, semantic closeness, or YAML declaration order.
- Templates do not inherit. `extends` and `abstract` were removed; a `paracell.yaml` containing either fails to load with an error naming the template and field. Migrate by writing the parent's definition directly into each template and deleting the parent template.
- `targets.<name>.source.path`: the repository to duplicate, relative to the project root (the directory containing `paracell.yaml`, the workspace); defaults to `.`. Absolute paths and paths leaving the project root are rejected. It must name the top level of a git repository; a subdirectory of a repository fails the source stage. Its worktree is created at the same relative path inside the cell directory (see Cell Directory Layout).
- `workspace.copy`: optional list of workspace-relative files or directories copied into the cell directory for every template. Nothing is copied by default. Absolute paths and paths leaving the workspace are rejected while loading. Copying happens in the source stage after every worktree exists; it copies real content (not symlinks) and overwrites anything at the same path, including files tracked by git. A listed path missing from the workspace fails the source stage.
- `targets.<name>.source.base`: the start point for a newly created cell branch, passed to `git worktree add` as written. `main` starts from the local `main`; `origin/main` starts from the freshly fetched `origin/main`. Omit it or use `current` to start from the repository's current `HEAD`. It is ignored when an existing branch is reused.
- Before creating a target worktree, Paracell runs `git fetch origin` when the repository has an `origin` remote; without `origin` it skips the fetch. A failed fetch fails the source stage.
- Every target source uses the branch `<prefix><ticket-id>` (for example `feat/123`). An existing local branch is reused as-is (no pull or rebase); otherwise an existing `origin/<branch>` gets a local tracking branch; otherwise a new branch is created from `base`. Reuse always applies; there is no branch mode setting.
- If the branch is already checked out elsewhere (the main working directory or another cell), `git worktree add` refuses it, the source stage fails, and the error appears in `paracell ls`. `paracell clean` removes the worktrees and the cell directory but keeps the branch.
- `targets.<name>.containers.<container>`: copies the running source container named `<container>` into the cell. `environment` adds environment variables (values are rendered with the template variables). `files` maps an absolute path inside the container to a path relative to that target's worktree and bind-mounts it.
- A target needs a `source`, `containers`, or both. Its containers are always copies (mode `target`).
- `dependencies`: names of running containers that the cell shares instead of copying. Each one is attached to the cell network with its existing aliases.
- Target and container names only have to be unique as YAML keys. Several targets may declare the same container, each with its own `environment` and `files`. Target names never appear in paths; they only qualify container names and gateway service roles. When names become equal after Paracell makes them safe for Docker (case, spaces, and symbols are ignored), Paracell keeps them apart by adding a short hash only to the colliding container names; names that do not collide are unchanged. Network aliases never get a prefix or hash.
- Targets with the same `source.path` share one worktree, because a cell has a single branch. No symlinks are created.
- `commanderCell.workspace.windows`: tmux windows and their startup commands. At least one command must use `{{.Command}}` for prompt dispatch through `fork --command`.

The issue's example configuration has prefix keys `feat` and `fix`, and template keys `feat`, `fix`, `review`, and `update`. These are independent namespaces even though two keys happen to be identical. If all four compatible templates contain `targets.repository`, a request for target `repository` matches all four and selects template `feat` by key order. If only `templates.update` contains `targets.web`, a request for `web` selects `update`; the template key itself is not the target match. For branch naming, pass `--prefix fix` to use `fix/` regardless of the selected template, or omit `--prefix` only when the CLI's default `feat/` is intended.

Prefer a template without containers when the task has no container dependency.

## Ticket-Backed Dispatch

The Paracell dispatcher stores the complete work package in a development ticket before dispatch. The current CLI accepts the ticket identifier through its legacy issue-named argument but does not create or fetch the ticket.

- Create the ticket through the project's available provider integration; do not pass a long body as a shell argument. For GitHub Issues, `gh issue create --body-file <path>` is one available method.
- Pass the provider's ticket identifier as a string to the positional `fork` argument; it need not be numeric.
- Keep `--command` short: tell the worker to read the ticket and treat it as the single source of truth. Inside the cell, the worker implements it with the `paracell-implement` skill.
- Use `paracell fork <ticket-id> --template <template> [--prefix <prefix>] --command <short-ticket-instruction>` with each argument passed separately. Omit `--prefix` to use `feat`.
- If ticket creation succeeds but `fork` fails, retain the ticket and report the failed cell. A normal `fork` with the same ticket identifier or name remains a duplicate.
- A compatible workspace window must deliver either `{{.Issue}}` or the short `{{.Command}}` instruction to the worker.

## Template Variables

Workspace window commands and container `environment` values are Go templates rendered before the shell starts. A misspelled variable is an error. The variable names are case-sensitive:

- `{{.Issue}}`: the string ticket identifier supplied to `fork`; the variable name is retained for CLI/template compatibility.
- `{{.Name}}`: the resulting cell name (the ticket identifier made safe for resource names).
- `{{.Project}}`: `project.name` from `paracell.yaml`.
- `{{.Command}}`: the value supplied through `fork --command`; the dispatcher uses a short instruction to read the ticket identified by `{{.Issue}}`. It is empty when omitted or when forked through the TUI.

Keep YAML, Go-template, and shell quoting distinct.

## Container Details

- Every cell with containers gets its own Docker network named `paracell-<project>-<cell>`. Copied containers join only that network, preserving usable aliases from their source container plus their container name, and the shared gateway joins the network for HTTP routes.
- Published TCP container ports follow the source container's bindings and use Docker-assigned random host ports. Unpublished source ports remain unpublished.
- Mounts of the source container are carried over as follows:
  - Named volumes are always copied into a new cell-specific volume (`docker volume create` and `cp -a`); a read-only mount stays read-only. There is no shared or read-only volume mode.
  - A bind mount whose host path is inside the project root is replaced with the same relative path inside the cell directory (`.paracell/cells/<cell>/<path relative to the project root>`), which mirrors the workspace. Without a cell directory (no source-backed target) the original host path is kept. For a container created by docker compose, only binds declared in the compose service are kept, and a bind outside the project root keeps the original host path (shared with the source). For other containers, a bind outside the project root is dropped.
  - Other mount types, such as tmpfs, are dropped.
  - A path listed in `files` replaces the source container's mount at the same path. Paths are compared after cleaning (`/data/` equals `/data`); two `files` entries for the same path must mount the same source.
- Dependency containers are not copied: the running container is attached to the cell network, and rollback and `clean` disconnect it only from that network.
- There is no database-specific configuration. A database container is copied like any other container, including its named volumes.

## Runtime State

- A cell only provides the execution environment. CellGroup is the aggregate root: it holds the shared issue, project, template, the ID of the development ticket it was started from (empty for a cell created by `fork`), resource drivers, and creation state, and is stored on its own. CommanderCell refers to it by CellGroupID and retains the workspace commands and the agent status (`pending` / `ready`); TargetCells / DependencyCells record membership with CellGroupID. Existing template syntax is unchanged.
- The development ticket holds only its ID, issue, title, and version; it has no status. A ticket has started when a CellGroup records its ID, and it is waiting otherwise. Which tickets to run and whether they are finished is decided outside Paracell (the outer loop); Paracell decides only whether a ticket may start (its plan and declared files), runs it in a cell, and cleans up. `paracell ls` shows the ticket title as the label, and the TUI finishes the selected ticket with `m` `m` (`paracell done`) or abandons a started one with `a` `a` (`paracell abandon`).
- The plans are one per project and hold one plan per registered ticket: its modify and create paths and its order. A plan leaves the plans when its ticket is done (released without checks, since the created files are on disk) or abandoned or dequeued (withdrawn, refused while a later plan modifies a file it creates). A queue entry holds only the ticket ID and the fork settings (template, prefix, command) and is removed with the ticket, so a ticket whose cell was cleaned can be started again. Every aggregate root (cells, tickets, plans, queue entries) carries a version: a write succeeds only with the stored version, advances it by one, and otherwise fails with `version conflict`.
- `done`, `abandon`, and `dequeue` on a ticket that no longer exists do nothing and succeed, because the outer loop may retry the same command. An abandoned ticket's cell stays and shows as a cell without a ticket until `paracell clean`.
- Tickets, plans, and queue entries are stored in `.paracell/state.db` with the cells. `queue` validates the declaration only at enqueue: a modify path must exist on disk or be declared create by an earlier plan; a create path must exist in neither; every violation is reported in one error, and an unknown template or prefix, an empty title, or an issue that already has a ticket or a cell is rejected before anything is registered, unless the issue is queued again with the same title, template, prefix, command, and declared paths, which succeeds without changes. Plans overlap when they share any declared path; a later ticket waits while any earlier overlapping plan remains. A cell started from the queue records the ticket ID on its CellGroup; its queue entry stays until the ticket is removed. Only `paracell start <ticket-id>` starts tickets: it starts the given ticket when it has no cell and its plan no longer overlaps an earlier one. A start that fails after creating the cell leaves it `failed` and the ticket started; abandon it, clean the cell, and queue again. A start that fails before creating the cell leaves the ticket waiting, and running `start` again retries it. Cells created by `fork` have no ticket and are never part of the queue judgment.
- A `.paracell/state.db` from Paracell 2.0.0 is migrated when it is opened: tickets that were `merged` or `excluded` are deleted and their plans and queue entries released, the ticket status column is dropped, and the review tables are dropped. Their cells stay and show as cells without a ticket until `paracell clean`. Waiting, implementing, and in-review tickets are kept as they are.
- Records saved with the former `done` flag are not converted. Clean existing cells before upgrading.
- An existing `.paracell/state.db` from before development tickets is not migrated; recreate it.
- A CellGroup ID, issue, or cell name addresses the cell for status changes or cleanup. SQLite records in the two earlier formats (CellGroup nested in the CommanderCell, and the Commander-owned format before it) are read into the new model and rewritten transactionally on their next change, preserving existing resources and execution state.

- `PARACELL_ROOT` points commands to the managed project root.
- `PARACELL_CELL` identifies the current cell inside its tmux session. When non-empty, perform development work directly in that cell instead of automatically dispatching again; the task issue need not match the cell identifier.
- `.paracell/state.db` is Paracell-managed SQLite state. `paracell init` creates the relational schema. Legacy JSON-backed state is left unchanged.
- `.paracell/cells/<cell>/` is the cell directory, a mirror of the workspace; tmux windows start there. Each target's worktree is `.paracell/cells/<cell>/<source.path>`, so with `source.path: .` the cell directory itself is the worktree.
- Without `PARACELL_CELL` / `PARACELL_ROOT`, `pending` and `ready` find the cell and project root from the nearest ancestor `.paracell/cells/<cell>` of the working directory.
- Root session names use `<project>-root`; cell sessions use `<project>-<cell>`.
- CLI lists and the TUI show the title of the cell's ticket, shortened when long, or the cell name for a cell without a ticket; tmux labels show the cell name. Always use the CellGroup ID, issue, or name—not the title—to address a cell.

Creation stages run in `source`, `containers`, `workspace` order. A failed cell keeps its failure stage and latest error for inspection. A cell started with `paracell start <ticket-id> --headless` records the workspace driver `headless`: its `workspace` stage creates nothing, and cleaning it removes no session. `headless` is chosen per start; `providers.workspace` still supports only `tmux`.

## Cell Directory Layout

```text
ws/                          .paracell/cells/<cell>/
  paracell.yaml
  .claude/            copy  →   .claude/
  frontend/  (repo)   worktree→ frontend/
  backend/   (repo)   worktree→ backend/
```

- Worktrees are created from the shallowest `source.path` to the deepest, so nested repositories (`.` and `services/api`) work; `clean` removes them deepest first.
- `clean` removes the whole cell directory, including copied files, only after every worktree was removed. If a worktree cannot be removed, the cell directory is kept to protect its work.
- Cells created by versions that used `.paracell/cells/<cell>/<target>/source` are not migrated. Clean them before upgrading.

## Source-of-Truth Checks

When this reference may be stale, inspect:

- `internal/engine/app/cli.go` for commands and environment behavior.
- `internal/engine/domain/template/template.go` and `internal/engine/domain/template/template_vars.go` for template fields and variables.
- `internal/engine/adapter/container/docker.go` for container copies and mounts.
- `internal/engine/adapter/config/yaml_config.go` for YAML mapping and validation.
- `internal/engine/usecase/init_project.go` for generated defaults.
- `internal/engine/adapter/agent/claude_settings.go` for the Claude Code hooks `paracell init` adds.
- `README.md` for the user-visible workflow.
