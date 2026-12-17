# Package layout

Rules for where code lives in the Go module of the repository.

## One module

- The repository root is the paracell module, `github.com/hgsg11/paracell`,
  and the only Go module of the repository. It builds the `paracell`
  binary.
- The software factory, the `paracell-factory` Temporal worker, lives in
  its own repository, `hgsg11/paracell-factory`, with its own rules. It
  runs `paracell` as a command and does not import the paracell module.
  The paracell module does not depend on Temporal and does not mention the
  factory.
- The CI, release, Nix, and Dependabot settings build and update only the
  paracell module. `cmd/paracell/build_config_test.go` checks that no
  factory setting is left in them.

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
