# Design review

What this review checks. Edit freely: this file is the whole checklist.

Before reviewing, read every file in `.claude/rules/` in full. Those files
are the design rules this review checks.

Review only code this change adds or modifies. Do not ask to restructure
existing code the change does not touch, and do not ask for new classes,
interfaces, or layers the spec does not need. Personal preference is not a
finding. Speculative abstractions, duplicated code, and hidden failures
belong to the AI slop review; do not report them here.

- **Repository rules**: the change breaks a rule in a file under
  `.claude/rules/`. Name the rule and the file, quote the code that breaks
  it, and name the invalid state, wrong result, or misplaced logic it
  allows.
- **Unstated invariants**: the change breaks a business rule from the spec
  or an invariant the code already states, even where no rule file covers
  it.
