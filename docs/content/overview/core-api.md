---
title: Core API and project format
description: Configure forge-independent inventory, lock, cache, waves, and task execution.
sidebar:
  order: 2
---

MOM Core is a Go module for loading and running project tasks. It has no
GitHub-specific types or built-in forge adapter; an extension provides remote
reference resolution and immutable inventory retrieval.

## Project files

The process working directory is not changed. Pass the project directory to
`mom.Options`; it must contain `mom.yml` and `mom.inventory.yml`.

`mom.yml` defines defaults and waves:

```yaml
defaults:
  parallel: true
  die-on-error: true
  timeout: 5m

waves:
  - id: verify
    entries:
      - id: lint
      - id: tests
        needs: [lint]
        timeout: 2m
```

Waves and tasks share one ID namespace. Entry IDs name tasks or nested waves;
`needs` names other entries in the same wave. Defaults are parallel execution,
stop-on-error, and a five-minute per-task timeout. Wave timeouts are inherited
task timeouts, not deadlines for the entire wave. Entries can override
`timeout`, `die-on-error`, and nested-wave `parallel`.

`mom.inventory.yml` lists imported task files and project task definitions:

```yaml
inventory:
  - "@tasks/common.yml"
  - "@@provider-specific-reference"
  - id: tests
    name: Run unit tests
    command: go test ./...
    timeout: 2m
```

Local `@` paths are relative to `mom.inventory.yml` unless absolute. `~/` and
`${NAME}` are expanded. Missing variables, unsupported shell expansion, and
invalid files are errors. Imported files contain only an `inventory` sequence
of task definitions; they cannot import other files or define defaults or
waves. Imports are processed in declaration order, followed by project task
mappings. A later definition replaces an earlier task as a whole. Every
definition is validated, including definitions that are replaced.

Tasks require nonempty `id` and `command`; `name`, `timeout`, and
`die-on-error` are optional. A task command is not run while loading
configuration or refreshing imports.

## Public Go API

An extension implements `mom.RemoteProvider`, which combines the small
`mom.RemoteResolver` and `mom.RemoteFetcher` interfaces:

```go
type RemoteProvider interface {
    ResolveRemote(context.Context, string) (mom.RemoteLocation, error)
    FetchRemote(context.Context, mom.RemoteLocation) (mom.RemoteFolder, error)
}
```

The resolver returns provider and inventory identities, a selected relative
folder, and an immutable revision. The fetcher receives that exact location
and returns the folder's regular files as slash-separated relative paths. Each
`mom.RemoteFile` contains its bytes and whether it is executable; the folder
must include `mom.inventory.yml` or `inventory.yml` at its root. If both exist,
`mom.inventory.yml` takes precedence. Unsafe paths and file/directory collisions
are rejected. These types are forge-neutral; reference syntax is owned by the
extension.

The core operations accept `mom.Options{ProjectDir, Provider}`:

- `mom.RefreshLock(ctx, options)` resolves every remote reference again,
  validates and caches content, then atomically writes
  `mom.inventory.lock`.
- `mom.Sync(ctx, options)` verifies references against the existing lock and
  fetches only cache entries that are missing. It never updates the lock.
- `mom.LoadProject(ctx, options)` loads and validates the inventory and graph.
  It uses cached locked content offline, or fetches a missing locked entry
  without resolving a newer revision.
- `mom.RunWaves(ctx, project, names...)` runs the named waves in argument
  order. `mom.RunTask(ctx, project, id)` runs a task independently.

Execution returns `mom.ExecutionResult`, including each command, exit code,
output, duration, and all observed failures. Continued execution after an
allowed failure does not turn the overall result into success.

## Lock and cache

Projects with remote references require `mom.inventory.lock`. Each entry
records the requested reference and its provider identity, inventory identity,
selected folder, and immutable revision. Refresh leaves an existing lock
untouched unless every remote import validates. Complete inventory folders are
stored by identity and revision in `.mom.cache/`. Sync can restore missing
files from the locked revision. Single-file caches from earlier versions are
not reused; run sync or refresh with a folder-capable provider to populate the
new cache. On first creation, the cache contains a `.gitignore` with `*`; an
existing cache directory is not modified.

Local-only projects do not require a lock, cache, provider, or network access.
The lock pins the selected version; cache reuse does not contact the resolver.

## Development and checks

Use Go 1.24 or newer. From a prepared checkout:

```sh
GOWORK=off go build ./...
GOWORK=off go vet ./...
bash scripts/test.sh
```

The test script runs the full Go regression suite with coverage and writes
coverage output under `/tmp` by default. Override the destination with
`COVERAGE_FILE`. `GOWORK=off` makes this module build independently. During sibling-checkout
development, a shared workspace at the dev-container workspace root can include
both checkouts, for example:

```sh
cd /workspaces/mom
go work init ./mom-core ./gh-mom
```

Keep the `go.work` outside this repository; no sibling checkout is needed to
build or test MOM Core.

For the complete repository checks, run `bash scripts/bootstrap.sh` in a
prepared environment and then `gh insitu run trunk-worthy`. Bootstrap uses the
GitHub CLI; the InSitu wave also runs Go formatting, vet, build, coverage tests,
spell checking, Markdown checks, and the documentation build. CI and the
dev-container use the same checked-in InSitu wave. The ready workflow reports
each check as a commit status before delivery to trunk; there is no separate Go
workflow. Cloud sandboxes do not run the GitHub Actions setup step automatically,
so bootstrap explicitly before checks. The dev container provides Go, Node.js,
and GitHub CLI; documentation builds require Node.js 20 or newer
(`npm ci && npm run build`).

TakT work begins on the issue branch with `gh tt workon -i <issue>` and is
saved with `gh tt wrapup`. Human maintainers run `gh tt deliver`; this project
does not automatically merge or publish a module release. The extension issue
depends on this core issue being delivered and a core version being published.

## Trust boundaries

Loading, validating, refreshing, and syncing never execute task commands.
Running a task executes its configured command using `sh -c`. Project and
local-import tasks run in the project directory; remote-import tasks run in
their cached inventory folder, where relative paths can access its files.
Commands can modify that folder, so later loads report changed cached files.
Project configuration and imported inventory are trusted code.
Local imports can name absolute paths and are not restricted to the project
directory. Remote providers are responsible for authenticating and retrieving
the exact immutable location supplied by the core.
