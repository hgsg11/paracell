# Coding standards

Rules for the code a change adds or modifies. Do not restructure code the
change does not touch. The design rules adapt the purpose-driven design
notes in mino-doc.

## Keep existing code working

- Preserve public signatures; add new parameters as optional with
  backward-compatible defaults.
- When a return type, name, or location changes, update every caller and
  import.
- Before changing a shared helper, check all its callers.
- Add a migration for every schema change.

## Handle errors the way the repository does

- Validate input at the entry point.
- Wrap errors with context instead of replacing them, and never swallow one.

## Business rules live in the model

- Validate in the constructor or factory so an object that breaks a
  business rule cannot exist, and keep every rule true after each operation
  that changes state.
- Expose operations that state an intent, such as `approve()`, instead of
  public setters. Do not return a collection callers can modify.
- Put logic that decides on, computes from, or changes an object's data in
  the type that owns the data, not in a helper, util, or static function.
  Logic that needs more than one aggregate root is a domain service, as
  `domain-model.md` describes.
- Enforce each business rule in exactly one place. A database constraint
  may back it up but must not be the only place.
- When an operation is rejected, leave stored state unchanged and send no
  message, charge, or notification.
- Do not merge code with different purposes because it looks alike.

## A method works on its own state

- A method that does not read or change its receiver's fields, and only
  operates on its arguments, belongs elsewhere. Move it to the type whose
  state it uses, or, when it uses no domain object's data, make it a plain
  function.
- Do not split a type so far that keeping one rule true needs walking
  several objects. Keep data that one rule checks together.

## Interfaces state the caller's purpose

- Define an interface in the package that uses it, as the use case ports in
  `internal/engine/usecase/ports.go` do, with only the methods that caller
  needs.
- Name its methods for the result the caller wants, not for the steps an
  implementation takes (`insertRow`, `callAPI`, `runGit`).
- Do not expose implementation types in its signatures, such as SQL rows,
  `exec.Cmd`, or a library's response types. Wrap implementation errors with
  context and return a domain error where the caller decides on the error.
- Add an interface only when it has two implementations, a real one and a
  test fake count, or when it isolates an external system. Do not add one
  only to mock a type the repository owns.

## Choose the branch form by what varies

- Behavior that differs by kind and is chosen once: one implementation per
  kind behind an interface, selected in one factory, DI binding, or
  registry, not with type-code switches in callers.
- A factory only selects and assembles. Keep business decisions in the
  model or a policy, and give each kind its own type instead of moving the
  switch into the factory.
- Behavior that changes as the object's own status changes: keep the
  transition rules in the object that owns the status; do not let callers
  pick the behavior from outside.
- A short guard or a value conversion used in one place: keep the `if` or
  `switch`.
- A branch kept only for a migration or rollout: write the condition for
  removing it in the commit message.

## Names

- Name types for their role and operations for their result. Avoid
  `Manager`, `Data`, `Info`, `Util`, `Common`, `Base`, `Helper`, `Misc`,
  `process`, `execute`, and names joined with `And` or `Or`. A use case is
  the exception: its type names the operation (`ForkCellUseCase`) and its
  one method is `Execute`, as in `internal/engine/usecase`.
- A boolean or a method returning one reads as a positive statement
  (`IsReady`, `HasTarget`), not a negation (`NotReady`, `IsNotEmpty`).
- A query is named for the answer it returns; a command is named for the
  result it makes happen.
- If the purpose-based name does not fit some of a type's fields or methods,
  the type has more than one purpose; split it instead of only renaming.

## No comments

- Do not write comments in code, including doc comments on exported
  identifiers and comments in tests. Make names, types, and test names carry
  the meaning instead. Explanations of why a change was made go in the
  commit message.
- Compiler and tool directives such as `//go:build` and `//go:embed` are
  not comments and stay.
- Leave existing comments in code the change does not touch. When a change
  edits code that has a comment, delete the comment instead of updating it.

## Tightening a rule on stored data

- When a change adds or tightens a rule on data that is already stored, such
  as the state database or files in a cell directory, decide how the
  existing data that breaks the rule is read: migrated, rejected with a
  clear error, or accepted on read. Do not let old data stop every command.
