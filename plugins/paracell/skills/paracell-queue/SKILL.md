---
name: paracell-queue
description: "Queue an already approved development ticket into the Paracell queue without asking anyone, declaring the files it will change in .paracell/plans/<ticket-id>.paths. Use outside a cell when an unattended agent or script asks to queue an approved ticket. Do not use for interactive requests, ticket preparation, or fork dispatch (use paracell), or inside a cell (use paracell-implement)."
---

# Paracell Queue

Use this skill outside a cell to register an approved development ticket with `paracell queue`, without a person in the loop. An unattended agent runs it, for example a resident agent that `claude -p` starts after a repository owner labels a ticket. The ticket was approved before this skill runs; its body is the single source of truth. Use the ticket provider available for the project; do not assume tickets are GitHub issues.

The interactive `paracell` skill prepares tickets with a person and dispatches with `paracell fork`. This skill never talks to a person and only queues; `paracell sync`, run elsewhere, forks the entry.

## Apply the Gate First

- If `PARACELL_CELL` is non-empty, do nothing: print why on one line, then `RESULT: rejected`.
- Resolve the project root from `$PARACELL_ROOT` or the nearest ancestor containing `paracell.yaml`. If there is none, report it and end with `RESULT: rejected`.

## Never Do These

- Ask a question or wait for a confirmation. When something is unclear, decide from the ticket and the code, or reject.
- Edit files other than the declaration file `.paracell/plans/<ticket-id>.paths`, commit, or change `paracell.yaml`.
- Run `paracell fork` or `paracell sync`.
- Edit the ticket body. The only write to the ticket is the result comment in step 11.

## Steps

1. **Read the ticket** with its comments through the provider's CLI (for GitHub Issues, `gh issue view <id> --comments`). The body is the source of truth; comments add context but do not override it.
2. **Select the template and branch prefix.** Read the complete root `paracell.yaml`. Select the template and the branch prefix by the rules in the `paracell` skill's "Select an Existing Template" section (`../paracell/SKILL.md`); follow that section instead of restating it here. Where that section would stop and explain, reject instead.
3. **Read the other declarations** with `paracell planned` (columns `KIND`, `PATH`, `ISSUE`, `NOTE` for every unfinished queue entry). When you declare a file another entry already declares, spell its path exactly the same way.
4. **Find the files to change.** Start from the files the ticket names. Search the code for the other files the ticket cannot be completed without changing: callers of a function whose signature changes, tests, documentation, and configuration. Add a file only when the code shows it must change; do not add files on a guess.
5. **Write each path** relative to the directory containing `paracell.yaml`, separated by `/`. Declare files only: no absolute path, no `..`, no directory or trailing `/`, and no glob characters (`*?[]{}`).
6. **Classify each path.** A file that exists on disk now is `modify`, including a file the ticket deletes. A file that does not exist is `create`. A file another queued entry declares as create is `modify`.
7. **Write a note** of 1–20 characters (after whitespace normalization) from the ticket title. It is only a display label.
8. **Write the declaration file** `.paracell/plans/<ticket-id>.paths` under the project root with the Write tool, not with a shell command, so a long list never goes through a command line. Write one path per line, the kind first and then the path, separated by spaces. Blank lines and lines starting with `#` are ignored:

   ```text
   # <ticket-id>: <note>
   modify internal/usecase/sync_cells.go
   create internal/domain/service/new_service.go
   ```

   Overwrite a file left from an earlier attempt for the same ticket. Paracell only reads the file; it stays after `queue`.
9. **Queue the ticket** with argument-safe execution, without an extra shell around an assembled string. `queue` takes no paths; it reads them from the declaration file:

   ```sh
   paracell queue <ticket-id> --template <template> [--prefix <prefix>] --note <note> --command <short-instruction>
   ```

   Use the same short instruction as the `paracell` skill, for example `Implement development ticket <ticket-id> as the single source of truth using the paracell-implement skill, verify its acceptance criteria, and create a PR referencing it with the provider's supported syntax.` Keep the requirements in the ticket, not in `--command`.

   On success `queue` prints `ready <ticket-id> (paracell sync starts it)` or `waiting <ticket-id> for <ids>`.
10. **Retry once, only for classification.** When `queue` rejects the entry only with `queue entry "<id>" has invalid paths:` lines of the forms `modify "<path>": does not exist on disk and no queued entry creates it` or `create "<path>": already exists on disk`, change the kind of each listed path in the declaration file to the other kind, then run `queue` once more. Do not retry any other error, including `create "<path>": already declared as create by <id>`, an unknown template or prefix, a path format or declaration file format error, a note length error, or an existing cell or entry for the ticket.
11. **Comment on the ticket** through the provider.
    - Queued: the selected template and why, the prefix, the declared `modify` and `create` paths, and the `queue` output (starts on the next `paracell sync`, or which tickets it waits for).
    - Rejected: the error, and what a person should fix in the ticket (for example, name the files to change, or name a target that a template provides) before labeling it again.
12. **End with the result line.** The very last line of your output is exactly one of the following, and appears nowhere else; the calling script relabels the ticket from it:

    ```text
    RESULT: queued
    RESULT: rejected
    ```

    Print `RESULT: queued` only when `paracell queue` succeeded. Every other ending, including a failed comment after a successful queue, still uses the line that matches the queue outcome.
