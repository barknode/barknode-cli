# Contributing to Barknode CLI

Thank you for helping improve the Barknode CLI.

## Development setup

Requirements:

- Go 1.24 or newer compatible toolchain

Run tests:

```bash
go test ./...
```

Run the CLI locally:

```bash
go run . --help
```

## Pull request workflow

The public GitHub repository accepts issues and pull requests. The private Barknode monorepo remains the source of truth; accepted public PRs are manually backported by the maintainer before the next tagged sync. Public-only commits may be overwritten by the next private-to-public sync if they are not backported.

Keep pull requests focused and reversible. Include tests for behavior changes where practical.

## Security reports

Do not report vulnerabilities in public issues. Email security@barknode.io instead.
