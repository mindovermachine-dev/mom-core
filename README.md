# InSitu Core

Forge-independent Go library for configuration, inventory, and task execution.
See the [core API and project format](docs/content/overview/core-api.md).

## Development

Use the dev container, or run `bash scripts/bootstrap.sh` in a prepared
environment. The script requires GitHub CLI authentication and Node.js.
Run `bash scripts/test.sh` for the Go regression suite and coverage,
`gh insitu run trunk-worthy` for all required checks, and `npm run build` for
the documentation site.

## License

[EUPL-1.2](LICENSE).
