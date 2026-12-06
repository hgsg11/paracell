---
name: paracell-implement
description: "Implement an identified development ticket inside a Paracell cell, verify the change, and deliver it through a pull request. Use for ticket-backed implementation work in a cell; do not use for outside-cell ticket preparation or dispatch."
---

# Paracell Ticket Implementation

Use this skill to implement an identified development ticket from inside a Paracell cell. The ticket is the single source of truth. Ticket providers vary by project; use the available provider integration rather than assuming GitHub Issues. Do not reopen finalized requirements unless a concrete blocker prevents implementation.

## Inspect the Cell Environment First

Before reading the ticket, find out where you are and what the cell contains. Use the `paracell` skill only for this inspection: read its configuration reference (`references/configuration.md`) to interpret what you find, and do not run its dispatch workflow or any lifecycle operation (`fork`, `queue`, `clean`) from inside the cell.

1. Read `PARACELL_CELL` (the current cell name) and `PARACELL_ROOT` (the project root). If `PARACELL_CELL` is empty, you are not in a cell; stop and report that instead of implementing.
2. Run `paracell ls` from `PARACELL_ROOT` and find the row for the current cell: its template, creation status, and any failed stage.
3. Read `PARACELL_ROOT/paracell.yaml` and the cell's template. From its `targets` and `dependencies`, determine:
   - each target repository, its worktree at `.paracell/cells/<cell>/<source.path>` (the cell directory mirrors the workspace, so `source.path: .` makes the cell directory itself the worktree), and the branch it is on (`git -C <worktree> branch --show-current`);
   - the containers copied for each target and the shared dependency containers (`docker ps --filter network=paracell-<project>-<cell>` when containers are enabled).
4. Report the environment in a few lines (cell, template, targets with worktree and branch, containers) before starting work. Make code changes only inside the target worktrees.

## Workflow

1. Confirm the current cell context and identify the supplied ticket. Read the full ticket through its provider integration. Paracell's current CLI may expose the identifier using the legacy `issue` argument or `{{.issue}}` variable; treat it as an arbitrary string identifier, not necessarily a number.
2. Decide who implements, as described in "Implement with ticket-to-pr-lite" below. When ticket-to-pr-lite implements, skip steps 3 and 4 and continue from its result.
3. Before editing, read the repository's coding rules in full in each target worktree: `CLAUDE.md` and every file in `.claude/rules/` when they exist. Follow them in every line you add or modify, ahead of the conventions of nearby code. Then inspect the relevant code. Implement only the ticket's scope; ask a focused question only when an unresolved requirement materially blocks safe implementation.
4. Run the relevant tests and checks, review the diff for unrelated changes, and report any verification that could not be completed.
5. Unless the user requests a different delivery, deliver the work as described in "Deliver Through a Pull Request" below.
6. Report the PR and verification results. Do not claim completion after tests alone when the requested/default delivery includes a PR. If repository access or push is blocked, preserve local work and report the blocker.

## Implement with ticket-to-pr-lite

Hand implementation and verification to ticket-to-pr-lite only when all of these hold for the target worktree:

- `.claude/ticket-to-pr/` exists in the worktree;
- the `ticket-to-pr-lite:ticket-to-pr` skill is available in this session;
- `delivery` in `.claude/ticket-to-pr/config.json` is `commit` or omitted (omitted means `commit`).

Then run `/ticket-to-pr-lite:ticket-to-pr <ticket>` in the target worktree and let it loop through implementation, fixes, verification, and reviews. It treats the ticket body as the spec, asks nothing by default, and ends with a commit without pushing or opening a PR.

- When it commits, continue with "Deliver Through a Pull Request".
- When it stops after four rounds without committing, do not push and do not open a PR. Report the remaining checks or findings and the path of its work directory (`.ticket-to-pr/<ticket>/`), and stop.

When any condition fails, implement and verify yourself with steps 3 and 4 of the Workflow. Never use ticket-to-pr-lite when `delivery` is `pr`: it would push and open its own PR next to the one you open.

Handle review feedback yourself as before: fix, commit, and push again without ticket-to-pr-lite. Read the coding rules of step 3 before fixing, and keep every fix within them.

## Deliver Through a Pull Request

Paracell does not push, open PRs, or follow reviews; you deliver the work yourself in each target worktree that has commits:

1. Commit every intended change, and check with `git -C <worktree> status` that nothing is left uncommitted.
2. Push the cell's branch: `git -C <worktree> push -u origin HEAD`.
3. Choose the PR base. Follow the branch rules of the repository when its `CLAUDE.md` or `.claude/rules/` in the worktree name the branch a PR targets. Otherwise use the cell's base: `source.base` of the target in the cell's template in `PARACELL_ROOT/paracell.yaml`, without a remote prefix such as `origin/`.
4. Write the PR body to a file outside the worktrees (for example in a temporary directory) and reference or close the ticket with the provider's supported syntax. For GitHub Issues, use a closing keyword such as `Closes #123`; do not use GitHub syntax for other providers.
5. Open the PR with `gh pr create --base <base> --head <branch> --title "<title>" --body-file <file>` run in the worktree (or the provider's tools for another provider). When a PR for the branch already exists, push to update it instead of opening another. Targets that share a source path share one worktree and branch, so they get one PR.
6. Report the PR URL. When the user or the reviewer sends you back to address review comments, read them with `gh pr view <URL> --comments` and `gh api repos/{owner}/{repo}/pulls/{number}/comments`, fix following the coding rules of Workflow step 3, commit, and push again. Describe what you addressed in the commit messages.

Do not merge the PR, and do not run `paracell done`, `paracell abandon`, `paracell dequeue`, `paracell clean`, or `paracell start` from inside the cell; finishing the ticket and cleaning the cell happen outside the cell.

Honor explicit requests for local changes only, no PR, or another delivery artifact. Do not automatically create another ticket or cell from inside the current cell.
