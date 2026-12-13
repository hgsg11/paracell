# Software factory

Rules for code under `internal/factory`, the Temporal worker that takes a
ticket from the GitHub Projects board through the engine to a merged or
closed pull request. `package-layout.md` places it next to the engine and the app.

## Layout

- `domain/ticket` holds the `Ticket` aggregate, its statuses and
  transitions, and the values the ports return that carry factory meaning,
  such as `Issue` and its `IssueState`, `RegisteredTicket`, `Feedback`, `StartResult`,
  `QueueReport`, and `AbandonResult`, and `BoardColumns`, which maps each
  status to a column of the board.
- `port` declares what the factory needs from outside: `EnginePort` for the
  engine, `TicketBoardPort` for the board, its cards, and the failure
  label, `TicketSourcePort` for pull requests, `AgentPort` for `claude -p`,
  and `EventPort` for delivering events between workflows.
- `workflow` holds the `enqueue`, `dispatch`, `dispatch-tick`, and
  `ticket-<id>` workflows and the table that routes each event to the
  workflows it drives.
- `activity` holds the activities. Each one calls one port method, and the
  agent activities also heartbeat so that a cancel reaches them.
- `adapter` holds the port implementations: `github` and `agent` run the
  `gh` and `claude` commands through `command`, the board through
  `gh api graphql`, and `temporal` delivers
  events with signal-with-start.
- `config` reads `paracell-factory.yaml`. The engine does not read it.
- `worker.go` registers the workflows and activities and creates the
  schedules and the `TicketStatus` search attribute.

## Dependencies

- `internal/factory` imports neither `internal/engine` nor `internal/app`.
  What it needs from the engine is a method of `EnginePort`, with plain
  values or factory types as arguments and results.
- `internal/app/engine_bridge.go` implements `EnginePort` with the engine's
  use cases. It only converts engine outputs and errors into factory types,
  such as `plan.ErrBlocked` into `ticket.StartResultWaiting`, and decides
  nothing. Only `internal/app` imports both the engine and the factory.
- `internal/factory/domain` imports neither Temporal nor any other package
  of `internal/factory`.
- `internal/engine/package_layout_test.go` checks these imports.

## Who does what

- The domain decides: which transitions are allowed, which issues are queue
  candidates, which cards were moved back or closed as not planned, which
  column shows each status, how many tickets may start, and which review
  feedback is new.
- A workflow runs steps and waits: it calls activities, calls the domain
  operation for each step, waits on signals and timers, and publishes
  events. It branches on what the domain returns, on signals, and on
  errors, but does not compute the answer it branches on.
- An activity calls a port and returns its result. It holds no rule.
- An adapter fetches and stores, and owns the text it writes for people,
  such as issue comments and agent prompts.

## The board is a copy

- The `Ticket` in its `ticket-<id>` workflow owns the status. The Status
  column of its card on the board is a copy that the workflow writes on
  every transition, so a column a person changes is written back on the
  next one.
- A failure is not a status. The factory adds the failure label and writes
  one comment, and the card stays in the column where it stopped. It does
  so only for a queue rejection caused by the ticket and for an abandon
  rejected by dependents; it never comments again while the label is on.
  An error in `enqueue` is retried by the next run. An error in a
  `ticket-<id>` workflow is retried by the activity's retry policy, and
  when that gives up, the workflow ends as Failed with no label and no
  comment; a person finds it with `temporal workflow list` and finishes
  the ticket by hand.

## The Ticket has no version

- `Ticket` is an exception to the rule in `domain-model.md` that every
  aggregate root holds a version. Its only owner and writer is its
  `ticket-<id>` workflow, which handles signals one at a time, and it has
  no store of its own; the query `status`, the search attribute
  `TicketStatus`, and the board only read it.
- Every other rule in `domain-model.md` and `coding-standards.md` applies to
  the factory domain.
