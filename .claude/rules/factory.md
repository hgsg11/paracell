# Software factory

Rules for code in the `factory` module, the Temporal worker that takes a
ticket from the GitHub Projects board through paracell to a merged or
closed pull request. `package-layout.md` places the module next to the
paracell module.

## Layout

- `factory/internal/domain/port` is the whole factory domain. It declares the four
  ports the factory needs from outside and the values they exchange:
  - `ParacellPort` for paracell. It only gives commands: `StartTicket`,
    `FinishTicket`, `AbandonTicket`, and `DropTicket` return only an error,
    and `TicketWorkdir` returns the Cell directory without asking paracell.
  - `TicketTrackerPort` for the board: which tickets are ready, waiting,
    started, withdrawn, or closed as not planned, whether one carries the
    failure label, the `Mark…` commands that set its status, and
    `ReportFailure`.
  - `CodeReviewPort` for pull requests, with `PullRequestLookup` and
    `PullRequestState`.
  - `AgentPort` for `claude -p`, with `QueueReport`, `ImplementRequest`, and
    `ResumeRequest`.
- A value in `factory/internal/domain/port` has no methods. It may have a `New`
  function that rejects values outside its fixed set, as `NewQueueResult`
  and `NewPullRequestState` do. The domain declares no entity and no
  decision.
- `factory/internal/workflow` holds the `enqueue`, `dispatch`, `dispatch-tick`, and
  `ticket-<id>` workflows and the table that routes each event to the
  workflows it drives. `factory/internal/workflow/event` declares `event.Port`,
  which delivers events between workflows, and
  `factory/internal/workflow/execution` declares `RunningTicketsPort`, which lists
  the issues of the running `ticket-<id>` workflows. Both are Temporal
  concerns and stay out of the domain.
- `factory/internal/activity` holds the activities. Each one calls one port method,
  and the agent activities also heartbeat so that a cancel reaches them.
- `factory/internal/adapter` holds the port implementations: `paracellcli`
  implements `ParacellPort` with the `paracell` command, `githubproject`
  implements `TicketTrackerPort` with `gh api graphql` and `gh issue`,
  `githubpr` implements `CodeReviewPort` with `gh pr`, `claude` implements
  `AgentPort` with `claude -p`, all through `command`, and `temporal`
  implements `event.Port` with signal-with-start and `RunningTicketsPort`
  with the workflow list.
- `factory/internal/config` reads `paracell-factory.yaml`. paracell does not read it.
- `factory/internal/worker.go` registers the workflows and activities and creates
  the schedules.
- `factory/cmd/paracell-factory` reads the flags and environment, assembles the
  adapters and the worker, and runs it in the project root.

## Dependencies

- The factory module does not require the paracell module and no Go file in
  it imports a paracell package. What it needs from paracell is a method of
  `ParacellPort`, which `paracellcli` carries out with a `paracell` command.
- The contract with paracell is only the command names and arguments, the
  exit code, and the Cell directory `.paracell/cells/<issue>` that the
  paracell README promises. Exit code 0 is success; any other exit code is
  an error that carries the standard error.
- `factory/internal/domain` imports only the standard library.
- `factory/internal/package_layout_test.go` checks these rules.

## Who does what

- The ticket tracker adapter `githubproject` owns the status. The Status
  column of a card on the board is the only record of a ticket's status,
  and only `githubproject` knows the column names and the name of the
  Status field.
- `githubproject` also decides which issues are ready, waiting, started,
  withdrawn, or closed as not planned, and writes the stage in a failure
  comment from the card's column. This is an exception to the rule in
  `domain-model.md` that an adapter does not decide what values mean: the
  board is the factory's ticket store and its columns carry the meaning.
  Which tickets the factory handles is not known to the adapter: they are
  the running `ticket-<id>` workflows, and the workflow passes their issue
  numbers in.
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
  so only for a queue rejection caused by the ticket and for a failed
  `paracell abandon`, whatever the reason; it never comments again while
  the label is on. The `StartTicket` and `AbandonTicket` activities run
  once without a retry. A failed start leaves the ticket in the queued
  column for the next dispatch. An error in `enqueue` is retried by the
  next run. Any other error in a `ticket-<id>` workflow is retried by the
  activity's retry policy, and when that gives up, the workflow ends as
  Failed with no label and no comment; a person finds it with
  `temporal workflow list` and finishes the ticket by hand.

## No aggregate, no version

- The factory domain has no aggregate root, so the version rule in
  `domain-model.md` has nothing to apply to. Every other rule in
  `domain-model.md` and `coding-standards.md` applies to the factory,
  except the adapter exception above.
