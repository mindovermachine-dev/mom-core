# Agent instructions

Follow issue-driven TakT development. Read
`.agents/skills/mom-takt/SKILL.md` when starting or handing off work. A human
runs `gh tt deliver` unless explicitly requested otherwise; do not merge pull
requests or bypass the ready workflow.

For documentation work, read `.agents/skills/mom-docs/SKILL.md`. Keep the
project documentation and commands consistent with the implementation.

Develop with Go 1.24 or newer. Keep the module independent of forge-specific
APIs and credentials. Use the repository's checks locally and in CI.

In a cloud sandbox, `copilot-setup-steps.yml` does not run. From the repository
root, run `bash scripts/bootstrap.sh` before checks; report missing tools,
permissions, or network access. The script requires the GitHub CLI.

Before working on tests, read and follow `.agents/skills/mom-unit-tests/SKILL.md`.
When making changes, read and follow
`.agents/skills/mom-lint-and-precommit/SKILL.md`.

@.agents/skills/mom-unit-tests/SKILL.md
@.agents/skills/mom-lint-and-precommit/SKILL.md
