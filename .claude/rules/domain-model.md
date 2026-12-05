# Domain model rules

Rules for where business rules live between the domain, the use cases, and
the ports and adapters. They apply to code a change adds or modifies.

## Ports and adapters only fetch and store

- An adapter returns what it read as is (text, bytes, rows, a response) and
  whether it was found. It does not parse, validate, or decide what a missing
  item means.
- A use case passes the raw data a port returns to a domain constructor or
  factory. It does not parse, convert, or validate that data itself.

## Rules about what input means live in the domain

- The format of input, its allowed values, whether it must exist, and the
  names or locations the application itself decides are domain rules. Put
  them in a domain `New` function or factory, so a value that breaks them
  cannot be built.
- Define types that carry domain meaning in the domain, even when a port
  returns them, not in the use case or port layer.

## Rules across aggregate roots are domain services

- A domain rule that needs more than one aggregate root, such as building
  the Cells from a template, is a domain service. Do not make it a method of
  one of the aggregates, and do not write it in a use case.
- Write a domain service as a function named `<Operation>Service` in a
  `*_service.go` file in the domain. `cell.InstantiateCellsService` is an
  example.
- The use case loads the aggregates through ports and passes them to the
  service.

## A single value stays a plain value

- When a value with a rule is only a string or another single plain value,
  do not define a type for it. Keep it as that plain value and enforce the
  rule in a `New` function that returns it, or in the `New` function or
  factory of the object that holds it. `cell.NormalizeCellNote` is an
  example.
- Define a type only when it holds more than one value or has operations of
  its own.
