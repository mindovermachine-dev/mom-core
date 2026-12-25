---
description: Run the project's InSitu fix-all wave and pre-commit hook when making changes. Use when validating changes against linting, spelling, and pre-commit checks.
metadata:
    github-path: skills/mom-lint-and-precommit
    github-pinned: c3b74df023c94d5286355b38fbb3f3f721966738
    github-ref: c3b74df023c94d5286355b38fbb3f3f721966738
    github-repo: https://github.com/mindovermachine-dev/how-we-work
    github-repo-id: "1328820090"
    github-tree-sha: deea51ac1ffb559d696258ba4f830e12c454e132
    mom-kind: rule
name: mom-lint-and-precommit
---
# Lint and pre-commit checks

Projects must include this rule in `AGENTS.md` using the installed skill's
path. Apply it when making changes, not merely because the rule was loaded.

## Validate changes

Run these commands from the repository root before completing changes:

```sh
gh insitu run fix-all
./.githooks/pre-commit
```

The `fix-all` wave is expected to run linting and formatting fixes, including
spell checking. The pre-commit script runs the project's required checks; run
it directly without making a commit or staging files. Use these as the primary
checks; do not rerun their individual tools unless needed to diagnose a failure
or verify a safety concern.

Before running either command, inspect the wave, hook, and working tree.
Fixers can rewrite files, including unrelated or uncommitted work. Preserve
other people's changes and ask for guidance if the commands cannot be run
safely.

Address failures caused by your changes and rerun the affected checks. Review
any automatic edits. If `gh insitu`, the wave, spell checking, the hook, or
required tools are missing, or a check cannot be run or fails, report it
explicitly. Do not silently skip checks or claim success.

Linters in `fix-all` fix issues automatically where possible. The spell checker
only detects issues; address them manually:

- Fix misspellings.
- Add valid project-wide terms to the configured dictionary, such as
  `.dict/repo.dictionary` when the project uses it.
- For file-specific exceptions, use a `cspell:ignore` directive with the
  appropriate comment syntax for that file, for example
  `<!-- cspell:ignore word -->` in Markdown.
- When files, directories, or text patterns should not be spell-checked, update
  the project's cspell configuration, such as `.cspell.jsonc`. Use narrowly
  scoped `ignorePaths` or `ignoreRegExpList` entries and verify they do not
  suppress unrelated content.
