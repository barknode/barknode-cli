# Barknode CLI

`barknode` is the open-source command line interface for Barknode uptime monitoring. It helps you authenticate, manage workspaces, create checks, configure integrations, and automate machine-client workflows from a terminal.

Public repository: <https://github.com/barknode/barknode-cli>

## Installation

### Homebrew

```bash
brew install barknode/tap/barknode
```

### Go install

```bash
go install github.com/barknode/barknode-cli@latest
```

### GitHub Releases

Download a signed archive for your platform from <https://github.com/barknode/barknode-cli/releases> and place the `barknode` binary on your `PATH`.

## Quick start

Create a configuration file at `~/.config/barknode/config.yaml`:

```yaml
api_url: https://barknode.io
keycloak_url: https://keycloak.barknode.io
realm: barknode
client_id: barknode-cli
workspace_id: "optional-default-workspace-id"
```

Local development can use `http://localhost` or loopback URLs; other HTTP URLs are rejected.

Authenticate with Barknode:

```bash
barknode login
```

Common commands:

```bash
barknode workspace list
barknode check list
barknode machine-client list --org-id <org-id>
```

Use `barknode --help` or `barknode <command> --help` for the full command reference.

## Configuration

The CLI reads `~/.config/barknode/config.yaml` by default. Override the path with `--config`.

Supported environment variables override matching file values:

| Variable | Purpose |
|---|---|
| `BARKNODE_API_URL` | Barknode API base URL |
| `BARKNODE_KEYCLOAK_URL` | Keycloak base URL |
| `BARKNODE_REALM` | Keycloak realm, defaults to `barknode` |
| `BARKNODE_CLIENT_ID` | CLI OAuth client ID |
| `BARKNODE_WORKSPACE_ID` | Default workspace ID |
| `BARKNODE_CA_FILE` | Custom CA bundle path |
| `BARKNODE_INSECURE_SKIP_VERIFY` | Allow insecure TLS verification for local development |

## Documentation

Full documentation is available at <https://barknode.io/docs/integrations/cli>.

## Development

Run the unit test suite:

```bash
go test ./...
```

The public repository is generated from Barknode's private source-of-truth repository on tagged releases. No private git history is transferred. Community pull requests are welcome in the public repository; accepted changes are manually backported by the maintainer before the next sync.

## License

Apache-2.0. See [LICENSE](LICENSE).
