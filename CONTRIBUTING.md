# Contributing to LGP MCP Servers

Thank you for your interest in contributing! This project provides MCP servers for IT service management platforms commonly used by MSPs (Managed Service Providers).

## Getting Started

1. **Fork** the repository
2. **Clone** your fork: `git clone https://github.com/your-username/lgp-mcp-servers.git`
3. **Bootstrap** each worktree with `make bootstrap`
4. **Verify** the checkout with `make verify`

## Prerequisites

- Go 1.27.5+, a C compiler, Git, Make and uv
- The Makefile runs pinned Go tools. uv installs CPython and the locked repository tools.

## Development Workflow

1. Create a feature branch: `git checkout -b feature/your-feature`
2. Make your changes
3. Run tests: `make test`
4. Run linter: `make lint`
5. Use a Conventional Commit subject, e.g. `feat(autotask): list active contracts`
6. Push and open a Pull Request

## Code Conventions

- **Structured logging** with `slog` (JSON to stderr)
- **Error wrapping** with `fmt.Errorf("context: %w", err)`
- **Context propagation** on all I/O operations
- **No global state** — pass dependencies via constructors
- **Table-driven tests** with the `-race` flag
- **No `any` type** unless deserializing JSON

## Project Structure

- `pkg/` — shared libraries importable by all servers
- `pkg/<server>/` — server-specific logic (one package per server)
- `cmd/` — binary entry points (one `main.go` per server)

Each server follows the same pattern:
1. `client.go` — API client with authentication and HTTP methods
2. `tools.go` (+ optional `tools_*.go`) — MCP tool registrations
3. `cmd/<server>/main.go` — entry point wiring config, client, and tools

## Adding a New Tool

1. Add the tool definition in the appropriate `pkg/<server>/tools*.go` file
2. Register it in the `RegisterTools()` function
3. Follow existing patterns for pagination, error handling, and response formatting
4. Use `mcputil.JSONResult()` for structured responses and `mcputil.ErrorResult()` for errors

## Adding a New Server

Use a lowercase slug with optional hyphens and digits, beginning with a letter. Omit the `-mcp` suffix.

```bash
make new-server NAME=sample-api
make build-sample-api-mcp
go test ./pkg/sampleapi
make verify
```

The generator creates `cmd/sample-api-mcp/main.go` and `pkg/sampleapi/`, then updates the README table and totals. Build targets discover commands automatically. Duplicate paths and package names are rejected. Only run the generator when adding a server to the checkout. The smoke test runs in a temporary copy.

Replace the sample ping with product tools and tests, update the README row and counts, and add an entry under `[Unreleased]` in the changelog. Declare environment keys in `config/env.schema.json` using `required` for `config.MustEnv` and `optional` for `config.OptEnv`. The `*` entry is shared. Omit servers without specific keys. Keep actual credentials outside the repository.

`make bootstrap` enables Git worktree configuration and sets this worktree's hooks path to `.venv/hooks`. Rerun it after recreating the virtual environment. The pre-push hook runs `make verify`. GitHub additionally runs OSV scans and cross-builds. See [versioning and rollout](docs/prd.md#versioning-and-rollout).

## Reporting Issues

Please include:
- Which MCP server is affected
- The tool name and parameters used
- The error message or unexpected behavior
- Your Go version (`go version`)

## License

By contributing, you agree that your contributions will be licensed under the MIT License.
