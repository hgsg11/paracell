# Implementation

How to implement and test the spec. Edit freely.

1. Before writing code, map the change: the files you will
   touch, the call chain from entry point to storage, the existing tests for
   that area, and the conventions of the surrounding code.
2. Implement every acceptance criterion and nothing else. Follow the rules
   first: CLAUDE.md, the linters, and the design rules in step 5. Follow the
   nearby code's conventions only where no rule applies, and do not copy a
   pattern from it that breaks a rule. Do not add unrequested dependencies,
   abstractions, fallbacks, or unrelated cleanup.
3. Keep existing code working:
   - Preserve public signatures; add new parameters as optional with
     backward-compatible defaults.
   - When a return type, name, or location changes, update every caller and
     import.
   - Before changing a shared helper, check all its callers.
   - Add a migration for every schema change.
4. Handle errors the way the repository does: validate input at the entry
   point, wrap errors with context instead of replacing them, and never
   swallow one.
5. Keep business rules in the model, in the code this change adds or
   modifies. Do not restructure code the change does not touch.
   - Validate in the constructor or factory so an object that breaks a
     business rule cannot exist, and keep every rule true after each
     operation that changes state.
   - Expose operations that state an intent, such as `approve()`, instead
     of public setters. Do not return a collection callers can modify.
   - Put logic that decides on, computes from, or changes an object's data
     in the class that owns the data, not in a helper, util, or static
     function.
   - Keep ports and adapters to fetching and storing. An adapter returns
     what it read as is (text, bytes, rows, a response) and whether it was
     found; it does not parse, validate, or decide what a missing item
     means.
   - Put the rules about what input means in the domain: its format,
     allowed values, whether it must exist, and names or locations the
     application itself decides. A domain constructor or factory builds the
     value object from the raw data a port returns, and the use case only
     passes that data along; it does not parse, convert, or validate it.
   - Define types that carry domain meaning in the domain, even when a port
     returns them, not in the use case or port layer.
   - Enforce each business rule in exactly one place. A database constraint
     may back it up but must not be the only place.
   - When an operation is rejected, leave stored state unchanged and send no
     message, charge, or notification.
   - Choose between implementations in one factory, DI binding, or
     registry, not with type-code switches in callers. A short input guard
     can stay an `if`. A factory only selects and assembles; keep business
     decisions in the model or a policy, and give each kind its own class
     instead of moving the switch into the factory.
   - Do not merge code with different purposes because it looks alike.
   - Name classes for their role and operations for their result; avoid
     Manager, Data, Info, Util, `process`, `execute`, And, and Or.
6. Write or update tests so each acceptance criterion has at least one test
   that would fail without the change:
   - Use Arrange / Act / Assert and name each test for its scenario and
     expected result. Put the criterion ID in the test name or a short
     comment, following the repository's test style.
   - Test observable behavior, including the error and boundary cases the
     spec settles. Prefer stubs and fakes to mocks; do not mock what the
     repository does not own; wrap it behind an interface instead.
   - Each test owns its data; share no mutable state between tests. Avoid
     dependence on wall-clock time, randomness, ordering, or sleeps.
   - Do not add coverage-ignore pragmas or lower coverage thresholds to make
     a check pass.
