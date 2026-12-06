# Package layout

Rules for where code lives under `internal`.

## The engine and the factory

- `internal/engine` is the parallel development engine. It holds the
  `domain`, `usecase`, `adapter`, `app`, and `query` packages.
- `internal/factory` is the software factory, the Temporal worker that
  drives the engine.
- The dependency runs one way only, from `internal/factory` to
  `internal/engine`. No package under `internal/engine` imports a package
  under `internal/factory`. `internal/engine/package_layout_test.go` checks
  this.
