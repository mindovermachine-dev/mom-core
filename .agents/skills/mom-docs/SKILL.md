---
description: Set up, write, and maintain project documentation with the Mind over Machine documentation theme. Use when creating or updating a project's documentation site, its content, or its theme configuration.
metadata:
    github-path: skills/mom-docs
    github-pinned: c3b74df023c94d5286355b38fbb3f3f721966738
    github-ref: c3b74df023c94d5286355b38fbb3f3f721966738
    github-repo: https://github.com/mindovermachine-dev/how-we-work
    github-repo-id: "1328820090"
    github-tree-sha: 2c672e35d710f32bb63937b544a474578ffd2949
    mom-kind: workflow
name: mom-docs
---
<!-- cspell:ignore mindovermachine -->

# Project documentation

Use the Mind over Machine documentation theme as the standard way to maintain
project documentation. The theme's own [documentation
content](https://github.com/mindovermachine-dev/mom-doc-theme/tree/main/docs/content)
is the reference for setup, configuration, and authoring features. Consult its
current guidance when working on a site; do not copy the theme's example
pages as project documentation.

## Inspect

- Read the project's existing documentation, package manifest, lock file,
  site configuration, build commands, and CI before making changes.
- Preserve existing content, URLs, navigation, and unrelated work. If adopting
  the theme would replace an existing site or require a destructive migration,
  ask for guidance before doing so.
- Determine the site's actual title, language, hosting origin, and base path
  from the project or its owner; do not invent deployment details.

## Set up the site

The theme is an Astro and Starlight project fetched by
[`remote-astro-theme`](https://github.com/mindovermachine-dev/remote-astro-theme),
not a theme to copy into the project. Follow the theme's
[getting-started guide](https://github.com/mindovermachine-dev/mom-doc-theme/blob/main/docs/content/guide/getting-started.md)
and [steering-config reference](https://github.com/mindovermachine-dev/mom-doc-theme/blob/main/docs/content/guide/steering-config.md).

- Keep project pages in `docs/content/`, optional assets in `docs/assets/`,
  and site settings in `docs/site.config.mjs`.
- Use `@mindovermachine-dev/remote-astro-theme` as a development dependency
  and provide the `dev`, `build`, and `preview` scripts documented by the
  theme. Reuse the project's package manager and lock file; use npm for a new
  project without an existing choice. The tool requires Node.js 20 or newer.
- Configure the theme as `mindovermachine-dev/mom-doc-theme@<ref>`. For
  reproducible builds, resolve a published tag or a full commit SHA and pin
  it; do not invent a release tag. Update the pin deliberately when adopting
  theme changes.
- Set project-specific `title`, `locales`, `defaultLocale`, `rootRedirect`, and
  `sidebar` explicitly so that theme demo defaults do not leak into the site.
  Configure the hosting origin and base path when known.
- Do not add a separate Astro project, copy the theme, or commit generated
  build output. Preserve existing project scripts and dependency conventions.

## Maintain content

- Write and update project-specific Markdown or MDX in `docs/content/` as
  functionality changes. Each page needs `title` and `description` front matter.
  Keep commands and examples consistent with the implementation.
- Organize navigation with the steering config and use `sidebar.order` when
  ordering pages matters. Keep links valid for the configured deployment base;
  root-absolute content links do not automatically gain that base.
- Preserve established URLs where possible. When moving a page, provide an
  appropriate redirect supported by the theme and update affected links.
- Use theme features only when needed and follow their current documentation.
  Keep the README concise and link to extended project documentation.

## Verify

- Run the project's documentation build and relevant checks after setup or
  content changes. Use the existing documented build command and inspect its
  output for broken content or configuration errors.
- Keep the documentation build available in CI using the same pinned theme and
  project lock file. Document setup and build prerequisites and commands.
- Report checks that could not be run, including missing dependencies or
  unavailable network access; do not claim that the site was verified.
