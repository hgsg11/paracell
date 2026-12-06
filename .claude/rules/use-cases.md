# Use case rules

Rules for what a use case in `internal/engine/usecase` may contain. They
apply to the use cases a change adds or modifies. `RequestReviewUseCase` is
an example.

## A use case only runs steps in order

- A use case runs a sequence: it loads aggregates through ports, calls
  domain constructors, operations, queries, and services, stores the result
  through ports, and returns its output. Its `Execute` reads as that
  sequence.
- It may loop over aggregates or sources to call a port for each one, and
  it may branch on what a domain query or decision returns, on whether
  input was given, and on errors, to choose the next step. It does not
  compute the answer it branches on.
- A method or function in a use case file is one step of that sequence, or
  a group of steps the use case runs more than once, such as `poll` or
  `pushReview`. Each step calls ports, domain code, or other steps.

## A use case declares nothing else

- A use case file declares only the use case type, which holds its ports,
  its `Input` and `Output` types and the types of their fields, and its
  steps. Ports go in `internal/engine/usecase/ports.go`.
- Do not declare constants, package variables, or helper types or
  functions in a use case file. Put each of them where its purpose belongs:
  - Business rules, decisions, counting, filtering, and selection go in the
    domain, as a method of the aggregate that owns the data, a `New`
    function or factory, or a domain service, as `domain-model.md`
    describes. `review.Review.UnhandledEvents` and `review.RequireCommitted`
    are examples.
  - Text for people, such as messages, labels, progress lines, and how a
    time or path is shown, goes in `internal/engine/adapter/output`. The
    use case returns structured output, and the app formats it, as
    `output.FormatReviewResult` formats `RequestReviewOutput`. When the use
    case reports progress while it runs, it calls a port that the output
    adapter implements, such as `ReviewProgressPort`.
  - Timing and other runtime settings, such as how long to wait between
    polls, are given by the app through a field of the use case, not set by
    a constant in the use case.
- Error messages that wrap an error with context or reject input at the
  entry point stay in the use case.
