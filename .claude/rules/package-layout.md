# Package layout

Rules for where code lives under `internal`.

## The engine, the factory, and the app

- `internal/engine` is the parallel development engine. It holds the
  `domain`, `usecase`, `adapter`, and `query` packages.
- `internal/factory` is the software factory, the Temporal worker that
  drives the engine through ports it declares itself.
- `internal/app` assembles the engine and the factory. It holds the CLI
  parsing and command dispatch, and `app.NewEngine`, which takes the project
  root and the command runner and returns the use cases the CLI runs and
  the read-only queries for templates and cell, queue, and ticket views.
- `cmd/paracell/main.go` only calls `app.Run` and exits with the code it
  returns.
- The dependencies run `cmd → internal/app → internal/engine` and
  `internal/app → internal/factory`, and no other way:
  - No package under `internal/engine` imports a package under
    `internal/app` or `internal/factory`.
  - No package under `internal/factory` imports a package under
    `internal/engine` or `internal/app`.
- `internal/engine/package_layout_test.go` checks the imports of
  `internal/engine` and `internal/factory`. `cmd/paracell/main_test.go`
  checks that `main.go` imports only `internal/app` and the standard
  library and only calls `app.Run`.
