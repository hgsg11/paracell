# Software factory

Rules for code under `internal/factory`, the Temporal worker that takes a
ticket from the GitHub Projects board through the engine to a merged or
closed pull request. `package-layout.md` places it next to the engine and the app.

## Layout

- `domain/port` is the whole factory domain. It declares the four ports the
  factory needs from outside and the values they exchange:
  - `ParacellPort` for the engine, with `QueuedTickets`, `StartResult`, and
    `AbandonResult`.
  - `TicketTrackerPort` for the board: which tickets are ready, withdrawn,
    or closed as not planned, whether one carries the failure label, the
    `Mark…` commands that set its status, and `ReportFailure`.
  - `CodeReviewPort` for pull requests, with `PullRequestLookup` and
    `PullRequestState`.
  - `AgentPort` for `claude -p`, with `QueueReport`, `ImplementRequest`, and
    `ResumeRequest`.
- A value in `domain/port` has no methods. It may have a `New` function that
  rejects values outside its fixed set, as `NewStartResult`,
  `NewQueueResult`, and `NewPullRequestState` do. The domain declares no
  entity and no decision.
- `workflow` holds the `enqueue`, `dispatch`, `dispatch-tick`, and
  `ticket-<id>` workflows and the table that routes each event to the
  workflows it drives. `workflow/event` declares `event.Port`, which
  delivers events between workflows; it is a Temporal concern and stays out
  of the domain.
- `activity` holds the activities. Each one calls one port method, and the
  agent activities also heartbeat so that a cancel reaches them.
- `adapter` holds the port implementations: `githubproject` implements
  `TicketTrackerPort` with `gh api graphql` and `gh issue`, `githubpr`
  implements `CodeReviewPort` with `gh pr`, `claude` implements `AgentPort`
  with `claude -p`, all through `command`, and `temporal` implements
  `event.Port` with signal-with-start.
- `config` reads `paracell-factory.yaml`. The engine does not read it.
- `worker.go` registers the workflows and activities and creates the
  schedules.

## Dependencies

- `internal/factory` imports neither `internal/engine` nor `internal/app`.
  What it needs from the engine is a method of `ParacellPort`, with plain
  values or `domain/port` types as arguments and results.
- `internal/app/engine_bridge.go` implements `ParacellPort` with the
  engine's use cases. It only converts engine outputs and errors into port
  values, such as `plan.ErrBlocked` into `port.StartResultWaiting`, and
  decides nothing. Only `internal/app` imports both the engine and the
  factory.
- `internal/factory/domain` imports only the standard library.
- `internal/engine/package_layout_test.go` checks these imports.

## Who does what

- The ticket tracker adapter `githubproject` owns the status. The Status
  column of a card on the board is the only record of a ticket's status,
  and only `githubproject` knows the column names and the name of the
  Status field.
- `githubproject` also decides which issues are ready, withdrawn, or closed
  as not planned, and writes the stage in a failure comment from the card's
  column. This is an exception to the rule in `domain-model.md` that an
  adapter does not decide what values mean: the board is the factory's
  ticket store and its columns carry the meaning. What the engine has
  registered is not known to the adapter, so the workflow passes it in.
- A workflow runs steps and waits: it calls activities, waits on signals
  and timers, and publishes events. It branches on the values ports return,
  on signals, and on errors. The order of the `Mark…` calls in the
  `ticket-<id>` workflow is the only thing that keeps the transitions in
  order. A workflow keeps only working values, such as the Cell directory,
  the agent session, the pull request number, and whether an abandon was
  asked for.
- An activity calls a port and returns its result. It holds no rule.
- An adapter fetches and stores, and owns the text it writes for people,
  such as issue comments and agent prompts.

## The board holds the status

- `Mark…` sets the card's Status to the column of that status and writes
  nothing when the card is already there, so an activity retry may call it
  again. When a person moves a card, the factory does not write it back;
  the column the person chose is the status.
- A failure is not a status. The factory adds the failure label and writes
  one comment, and the card stays in the column where it stopped. It does
  so only for a queue rejection caused by the ticket and for an abandon
  rejected by dependents; it never comments again while the label is on.
  An error in `enqueue` is retried by the next run. An error in a
  `ticket-<id>` workflow is retried by the activity's retry policy, and
  when that gives up, the workflow ends as Failed with no label and no
  comment; a person finds it with `temporal workflow list` and finishes
  the ticket by hand.

## No aggregate, no version

- The factory domain has no aggregate root, so the version rule in
  `domain-model.md` has nothing to apply to. Every other rule in
  `domain-model.md` and `coding-standards.md` applies to the factory,
  except the adapter exception above.
