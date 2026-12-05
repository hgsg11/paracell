# Implementation

How to implement and test the spec. Edit freely.

1. Before writing code, read CLAUDE.md and every file in `.claude/rules/`
   in full. They are this repository's coding rules, and they apply to every
   line you add or modify, in the first round and in fix rounds.
2. Map the change: the files you will touch, the call chain from entry
   point to storage, the existing tests for that area, and the conventions
   of the surrounding code.
3. Implement every acceptance criterion and nothing else. Follow the rules
   first: CLAUDE.md, the files in `.claude/rules/`, and the linters. Follow
   the nearby code's conventions only where no rule applies, and do not copy
   a pattern from it that breaks a rule. Do not add unrequested
   dependencies, abstractions, fallbacks, or unrelated cleanup.
4. Write or update tests so each acceptance criterion has at least one test
   that would fail without the change:
   - Use Arrange / Act / Assert and name each test for its scenario and
     expected result. Put the criterion ID in the test name, not in a
     comment.
   - Test observable behavior, including the error and boundary cases the
     spec settles. Prefer stubs and fakes to mocks; do not mock what the
     repository does not own; wrap it behind an interface instead.
   - Each test owns its data; share no mutable state between tests. Avoid
     dependence on wall-clock time, randomness, ordering, or sleeps.
   - Do not add coverage-ignore pragmas or lower coverage thresholds to make
     a check pass.
