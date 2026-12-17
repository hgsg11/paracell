# Package layout

Rules for where code lives in the two Go modules of the repository.

## Two modules

- The repository root is the paracell module, `github.com/hgsg11/paracell`.
  It builds the `paracell` binary.
- `factory/` is the software factory module,
  `github.com/hgsg11/paracell/factory`. It builds the `paracell-factory`
  binary, the Temporal worker. `factory.md` describes it.
- Neither module requires the other, and there is no `go.work`. The
  factory runs `paracell` as a command and does not import the paracell
  module. The paracell module does not depend on Temporal.

## The engine and the app

- `internal/engine` is the parallel development engine. It holds the
  `domain`, `usecase`, `adapter`, and `query` packages.
- `internal/app` assembles the engine. It holds the CLI parsing and
  command dispatch, and `app.NewEngine`, which takes the project root and
  the command runner and returns the use cases the CLI runs and the
  read-only queries for templates and cell, queue, and ticket views.
- `cmd/paracell/main.go` only calls `app.Run` and exits with the code it
  returns.
- The dependencies run `cmd → internal/app → internal/engine`, and no other
  way: no package under `internal/engine` imports a package under
  `internal/app`.
- `internal/engine/package_layout_test.go` checks the imports of
  `internal/engine`, that the paracell `go.mod` does not require Temporal,
  and that no Go file of the paracell module mentions the factory.
  `cmd/paracell/main_test.go` checks that `main.go` imports only
  `internal/app` and the standard library and only calls `app.Run`.
