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
5. Unless the user requests a different delivery, hand the work to review as described in "Deliver Through Review" below.
6. Report the PR and verification results. Do not claim completion after tests alone when the requested/default delivery includes a PR. If repository access or push is blocked, preserve local work and report the blocker.

## Implement with ticket-to-pr-lite

Hand implementation and verification to ticket-to-pr-lite only when all of these hold for the target worktree:

- `.claude/ticket-to-pr/` exists in the worktree;
- the `ticket-to-pr-lite:ticket-to-pr` skill is available in this session;
- `delivery` in `.claude/ticket-to-pr/config.json` is `commit` or omitted (omitted means `commit`).

Then run `/ticket-to-pr-lite:ticket-to-pr <ticket>` in the target worktree and let it loop through implementation, fixes, verification, and reviews. It treats the ticket body as the spec, asks nothing by default, and ends with a commit without pushing or opening a PR.

- When it commits, continue with "Deliver Through Review"; `paracell review` (or your own push and PR when `providers.review` is not `github`) delivers the commit.
- When it stops after four rounds without committing, do not run `paracell review` and do not push. Report the remaining checks or findings and the path of its work directory (`.ticket-to-pr/<ticket>/`), and stop.

When any condition fails, implement and verify yourself with steps 3 and 4 of the Workflow. Never use ticket-to-pr-lite when `delivery` is `pr`: it would push and open its own PR next to the one Paracell delivers.

Handle review feedback yourself as before: after `paracell implement`, fix, commit, and run `paracell review` again without ticket-to-pr-lite. Read the coding rules of step 3 before fixing, and keep every fix within them.

## Deliver Through Review

Check `providers.review` in `PARACELL_ROOT/paracell.yaml`.

When it is `github`, Paracell pushes, opens the PRs, and waits for the review; a person merges. Do not push or create PRs with `gh` yourself:

1. Commit every change. `paracell review` fails while any worktree has uncommitted changes.
2. Write the PR body to a file outside the worktrees (for example in a temporary directory). Paracell appends the ticket closing reference (`Closes #<issue>` on GitHub), so you do not need to add it.
3. Run `paracell review --title "<title>" --body-file <file>` **in the background** (for example with Bash `run_in_background`), then end your turn. It opens one PR per target that has commits, moves the cell's development ticket to in review, and waits without using tokens. Claude Code wakes you with its output when it exits.
4. When you are woken, follow the output:
   - New reviews or comments: the message lists, per PR, the target name, the PR URL, the worktree (`$PARACELL_ROOT/<path>` for a relative one), and the counts, headed by the time after which they are new (or "すべて" the first time). In that worktree, read the conversation and review bodies with `gh pr view <URL> --comments` and the line comments with `gh api repos/{owner}/{repo}/pulls/{number}/comments`, and address only what was written after the shown time. Then run `paracell implement`, fix following the coding rules of Workflow step 3, commit, and run `paracell review` (no arguments after the first time) in the background again. Describe what you addressed in the commit messages.
   - Every PR approved: report that the PRs wait for a person to merge, and stop. `paracell review` does not merge.
   - Merged or closed: report the result.
   - Partly merged and partly closed, or closed while a later ticket depends on the files this one creates: stop; a person decides with `paracell merged` or `paracell abandon`.
5. If the background command is cut off by a time limit, run `paracell review` (no arguments) in the background again; it resumes waiting without delivering an event twice.

Never write comments, reviews, or replies on the PRs yourself: Paracell treats every new comment as review feedback, so your own comment would wake you again in a loop. Put responses in commit messages instead.

When `providers.review` is `none` or omitted, commit and push the intended changes, then create or update a review-ready PR against the appropriate base branch with the provider's tools. Reference or close the ticket using the provider's supported syntax. For GitHub Issues, use the appropriate GitHub closing keyword such as `Closes #123`; do not use GitHub syntax for other providers. Right after creating the PR, run `paracell review` to move the cell's ticket to in review. When review comments send you back, run `paracell implement` before editing and `paracell review` again after pushing the fixes.

Do not run `paracell merge`, `paracell merged`, `paracell abandon`, or `paracell sync` from inside the cell; a person runs those from outside.

Honor explicit requests for local changes only, no PR, or another delivery artifact. Do not automatically create another ticket or cell from inside the current cell.
