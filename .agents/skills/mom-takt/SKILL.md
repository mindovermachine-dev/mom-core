---
description: Work on issues using the TakT trunk-based development workflow, including issue branches, wrapup, human-led delivery, and the ready quality gate. Use when starting, updating, or handing off work in a TakT repository.
metadata:
    github-path: skills/mom-takt
    github-pinned: c3b74df023c94d5286355b38fbb3f3f721966738
    github-ref: c3b74df023c94d5286355b38fbb3f3f721966738
    github-repo: https://github.com/mindovermachine-dev/how-we-work
    github-repo-id: "1328820090"
    github-tree-sha: aec9c1b407cc2ecfbde129d7a6d2be9a4024436c
    mom-kind: workflow
name: mom-takt
---
<!-- cspell:ignore responsibles takt workon wrapup -->

# TakT development workflow

TakT is an issue-driven, trunk-based workflow. `main` is the single long-lived,
shippable trunk; development takes place on short-lived branches. Pull requests
are optional integration surfaces, not the normal delivery mechanism or a
required quality gate.

Consult the current [`gh-tt` workflow
guide](https://github.com/devx-cafe/gh-tt/blob/main/docs/content/guide/workflow.md)
and command documentation. Check the repository's existing instructions,
TakT configuration, workflows, working tree, branch, and issue context before
acting. Preserve unrelated work and never rewrite history or change branches
when doing so would overwrite it.

## Work on an issue

- Work in the repository containing the issue. For cross-repository work, use
  a separate issue and short-lived branch in each repository.
- With authorization to start the issue, use `gh tt workon -i <issue>` to
  create or resume its issue branch. This may assign the issue and update its
  project status. Use `--no-assign` when assignment should not be changed.
- Make focused changes, run the applicable checks, and report results.
  Engage the relevant `RESPONSIBLES` during development as the project
  requires; their involvement is mentorship, not a mandatory PR approval.
- When authorized to commit and push, `gh tt wrapup` saves progress on the
  issue branch and may notify responsibles. It stages all changes when
  nothing is already staged; inspect the worktree first, or use its explicit
  `-- add` form to stage only intended paths. Preserve existing staged work.

## Human-led delivery

By default, the human runs `gh tt deliver`; do not run it, trigger an
equivalent delivery, or create a release unless explicitly requested. Hand off
the repository, issue, branch, checks, and any remaining blockers.

Delivery squeezes the issue branch into one commit on a `ready/**` branch.
The configured ready workflow runs quality gates and, if successful, can
fast-forward the trunk and clean up branches and the issue. This behavior
depends on the repository's actual workflows, permissions, secrets, and branch
policies; verify them rather than assuming delivery or cleanup succeeded.
Failed checks require further work and another delivery. Do not push directly
to trunk or bypass a failed gate.

If GitHub's agent integration creates a PR or a `copilot/*` branch, do not
merge the PR as the default path. Identify the resulting branch and consult
the maintainer about bringing the work onto an issue branch that TakT can
deliver. Some repositories have an optional `pr-to-ready` workflow; approving
or triggering it may initiate delivery, so do not do so without explicit
authorization. Do not assume a cloud agent can reuse a pre-created issue
branch or suppress an automatically created PR; verify the chosen entry point.

## Repository setup

The shared `init-takt-devcontainer` setup provides the TakT dev container,
checks, hooks, and workflow templates. Inspect the repository's actual
configuration before relying on them. In particular:

- The issue-branch workflow runs development checks; the ready-branch workflow
  runs the delivery gate and can advance trunk.
- The main and semantic-version workflows may contain project-specific
  deployment placeholders. Do not claim a deployment is configured until it
  is implemented and verified.
- The supplied ready workflow expects `READY_PUSHER` to be configured
  securely. Never put credentials in the repository or ask a user to reveal
  them in chat.
- The optional PR-to-ready workflow is a compatibility path, not a prerequisite
  for TakT. Treat any automated transition to `ready/**` as delivery.

Use the project's InSitu checks for the same quality gates across environments.
If a command, permission, workflow, or required service is missing, report
the blocker rather than silently replacing the TakT process.
