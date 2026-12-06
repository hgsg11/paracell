# Domain model rules

Rules for where business rules live between the domain, the use cases, and
the ports and adapters. They apply to code a change adds or modifies.

## Ports and adapters only fetch and store

- An adapter fetches and stores. When it owns an external format, such as
  the lines of a file it reads, it decides where that data lives and reads
  its syntax into plain values, as `workspacefile.DeclaredPaths` reads
  `modify` and `create` lines into path strings. It does not check what the
  values mean, and it returns a missing item as empty or not found without
  deciding what that means.
- A use case passes the plain values a port returns to a domain constructor
  or factory. It does not parse, convert, or validate them itself.

## Rules about what input means live in the domain

- The allowed values of input and whether it must exist are domain rules.
  Put them in a domain `New` function or factory, so a value that breaks
  them cannot be built, as `plan.NewPlan` checks the declared paths.
- Define types that carry domain meaning in the domain, even when a port
  returns them, not in the use case or port layer.

## Rules across aggregate roots are domain services

- A domain rule that needs more than one aggregate root, such as building
  the Cells from a template, is a domain service. Do not make it a method of
  one of the aggregates, and do not write it in a use case.
- Write a domain service as a function named `<Operation>Service` in a
  `*_service.go` file in the domain. `cell.BuildSourceResourcesService` is an
  example.
- The use case loads the aggregates through ports and passes them to the
  service.
- A domain service only decides. It reads the aggregates it is given and
  returns a result, such as a boolean, a selection, a built value, or an
  error, without changing them. Steps that change state, such as "move the
  ticket, then remove its plan, then delete its review", belong to the use
  case, which calls each aggregate's operation in turn.

## Domain subpackages do not depend on each other

- A domain subpackage, such as `cell`, `agent`, `template`, or `ticket`,
  imports no other domain subpackage. It may import only the root `domain`
  package, which holds the common errors.
- Logic that needs more than one subpackage, such as building the Cells of
  a `cell.CellGroup` from a `template` spec, goes in
  `internal/engine/domain/service` as a domain service.
  `service.InstantiateCellsService` is an example.
- When a subpackage keeps a value that another subpackage validates, such as
  the driver a Cell was created with, it keeps the plain value. The rule on
  the allowed values stays in the one subpackage that owns it.

## Domain code has functional cohesion and data coupling

- Every function, method, and type in the domain has functional cohesion:
  all of it serves one purpose. Do not put steps in it only because they
  run in sequence, use the same data, or happen at the same time.
- Every dependency in the domain is data coupling: a function or method
  receives only the aggregates or values it reads, as arguments, and returns
  its result. It does not take a flag that selects what it does, a
  container such as `usecase.CellSet` when it reads one part, or shared
  mutable state, and it does not change another aggregate's fields.
- Do not split further than a purpose. A piece that has no purpose of its
  own, or a split that makes keeping one rule true walk several objects,
  stays together.

## Every aggregate root has a version

- Every aggregate root holds a version for optimistic locking, as
  `cell.CommanderCell` holds `Version`. An aggregate root a change adds
  gets one from the start.
- The domain only reads the version. Only the aggregate's factory
  `Restore` sets it, and only the state adapter advances it.
- The state adapter writes an aggregate only when the stored version equals
  the version the caller holds, advances it by one in the same write, and
  otherwise fails with `domain.ErrVersionConflict`. A new, unsaved aggregate
  has version zero.

## A single value stays a plain value

- When a value with a rule is only a string or another single plain value,
  do not define a type for it. Keep it as that plain value and enforce the
  rule in a `New` function that returns it, or in the `New` function or
  factory of the object that holds it. The title that
  `ticket.NewDevelopmentTicket` normalizes is an example.
- Define a type only when it holds more than one value or has operations of
  its own.
- A value limited to a fixed set, such as `cell.CellStatus` or
  `agent.AgentTrigger`, is the exception: give it a type with its constants
  and a `New` function that rejects any other value.
