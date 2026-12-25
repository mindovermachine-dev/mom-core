---
description: Write, change, review, or run unit tests using Detroit-style testing, maintained test data, coverage, and a single regression-test entry point. Use when implementing or fixing behavior that needs tests or working on the repository's test suite, fixtures, or coverage configuration.
metadata:
    github-path: skills/mom-unit-tests
    github-pinned: c3b74df023c94d5286355b38fbb3f3f721966738
    github-ref: c3b74df023c94d5286355b38fbb3f3f721966738
    github-repo: https://github.com/mindovermachine-dev/how-we-work
    github-repo-id: "1328820090"
    github-tree-sha: c747c15539c189559b50dc50b170cbde5841a503
    mom-kind: rule
name: mom-unit-tests
---
# Unit testing

Apply this guidance when working on tests, related infrastructure, or behavior
that needs tests. Including it in project instructions does not require test
changes or a test run for unrelated tasks.

Use the repository's existing language, test framework, and conventions. First
inspect its tests, test data, coverage configuration, and test commands. Adapt
this guidance to the project rather than introducing a new framework or
duplicating an existing entry point.

## Test behavior

- Prefer the Detroit (classical) school over the London (mockist) school:
  exercise real collaborating code when practical and assert observable
  behavior rather than internal calls or implementation details.
- Isolate slow, nondeterministic, costly, or external boundaries with
  appropriate fakes, stubs, or mocks. Verify interactions when they are part
  of the behavior or contract, not simply because a call was made.
- Add focused tests for changed behavior, regressions, important edge cases,
  and failure paths. Keep tests independent, repeatable, and understandable.

## Maintain test data

- Treat fixtures, builders, factories, and sample inputs as maintained test
  code. Update them when behavior or schemas change and remove obsolete data.
- Reuse existing helpers where appropriate; keep data minimal and make the
  values relevant to each assertion clear. Avoid unnecessary duplication and
  hidden dependencies between tests.
- Use synthetic or properly sanitized data. Do not add credentials, personal
  information, or other sensitive production data to the repository.

## Measure coverage

- Run unit tests with the project's coverage tooling and include the relevant
  production code in the report. Preserve and enforce existing coverage gates.
- Use uncovered code to identify meaningful missing tests, especially for
  important branches and failure paths. Coverage is a diagnostic, not proof
  of correctness; do not write meaningless tests merely to raise a number.
- Do not invent a coverage threshold. If none exists, report the measured
  coverage and any significant gaps; agree on a threshold with the team.

## One regression-test entry point

- Maintain one documented command that runs the project's entire automated
  regression suite, including unit tests and their coverage measurement.
  Prefer the existing entry point; if none exists, add a small, conventional
  wrapper using the project's existing tooling.
- The command must propagate test and configured coverage-gate failures as a
  nonzero exit status. Document prerequisites, including services or tools,
  and do not silently omit suites when they are unavailable.
- Keep targeted test commands available for development, but use the same
  regression entry point locally and in CI where applicable.

## Verify

Run the smallest relevant tests while working, then run the regression entry
point when feasible. Report the command, outcome, and coverage; explicitly
identify anything not run and why. Preserve unrelated work and existing
project conventions.
