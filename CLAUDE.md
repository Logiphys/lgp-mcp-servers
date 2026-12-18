# LGP MCP — Go Monorepo

## Project Context

Go monorepo consolidating all Logiphys MCP servers into single-binary deployments.

- **Requirements and design** — `docs/prd.md`, `docs/design/README.md`, `docs/decisions/0001-foundation.md`
- **MCP Library**: `github.com/mark3labs/mcp-go`
- **Go Version**: 1.27.5 (go.mod)

## Repository Layout

- `pkg/` — shared libraries (resilience, apihelper, mcputil, config) — importable by all servers
- `pkg/<server>/` — server-specific logic (one package per server)
- `cmd/` — binary entry points (one `main.go` per server)
- `config/` — example configuration files
- `scripts/` — build and deployment scripts

## Conventions

- Go 1.27.5, type hints everywhere (no `any` unless deserializing JSON)
- `slog` for structured logging (JSON to stderr)
- Table-driven tests with `-race` flag
- `golangci-lint` for linting
- Error wrapping with `fmt.Errorf("context: %w", err)`
- Context propagation on all I/O operations
- No global state — pass dependencies via constructors

## Build

```bash
make build       # all servers, current platform
make build-all   # all servers, all platforms (darwin/arm64, darwin/amd64, windows/amd64)
make build-NAME  # single server (e.g., make build-autotask-mcp)
make test        # all tests with -race
make lint        # golangci-lint
```

## References

- Autotask Go Reference: `github.com/tphakala/autotask-mcp`
- RocketCyber Reference: `github.com/wyre-technology/rocketcyber-mcp`

## Important

- Manage repository tooling with uv and the committed uv.lock.
- No interactive editors (nano etc.)
- Absolute paths
- Ask before destructive actions (delete, overwrite)

## Pinned stack

- Use `svelte@5` (npm, resolved 5.61.1 on 2026-12-18), NEVER an older version.
- Use `@sveltejs/kit@3` (npm, resolved 3.5.3 on 2026-12-18), NEVER an older version.
- Use `tailwindcss@4` (npm, resolved 4.3.5 on 2026-12-18), NEVER an older version.
- Use `vite@8` (npm, resolved 8.4.4 on 2026-12-18), NEVER an older version.
- Use `typescript@7` (npm, resolved 7.1.2 on 2026-12-18), NEVER an older version.
- Use `prettier@3` (npm, resolved 3.10.3 on 2026-12-18), NEVER an older version.
- Use `eslint@10` (npm, resolved 10.17.0 on 2026-12-18), NEVER an older version.
- Use `husky@9` (npm, resolved 9.1.7 on 2026-12-18), NEVER an older version.
- Use `lint-staged@17` (npm, resolved 17.7.0 on 2026-12-18), NEVER an older version.
- Use `fallow@3` (npm, resolved 3.59.0 on 2026-12-18), NEVER an older version.
- Use `vitest@5` (npm, resolved 5.1.2 on 2026-12-18), NEVER an older version.
- Use `@playwright/test@1` (npm, resolved 1.66.1 on 2026-12-18), NEVER an older version.
- Use `bun@1` (npm, resolved 1.4.5 on 2026-12-18), NEVER an older version.
- Use Rust toolchain `1.100.1` (stable on 2026-12-18, pinned in rust-toolchain.toml), NEVER an older one.
- Use Swift toolchain `6.4.4` (stable on 2026-12-18, pinned in .swift-version), NEVER an older one.
- Use PyPI package `pytest>=9.2.0,<10` (resolved 9.2.0 on 2026-12-18), NEVER an older version.
- Use PyPI package `ruff>=0.17.8,<0.18` (resolved 0.17.8 on 2026-12-18), NEVER an older version.
- Use PyPI package `ty>=1.5.0,<2` (resolved 1.5.0 on 2026-12-18), NEVER an older version.
- Use PyPI package `vulture>=2.16,<3` (resolved 2.16 on 2026-12-18), NEVER an older version.
- Use PyPI package `prek>=0.6.1,<0.7` (resolved 0.6.1 on 2026-12-18), NEVER an older version.
- Use CPython `3.15.3` (latest final release on 2026-12-18, pinned in .python-version; `requires-python = ">=3.15"` in pyproject.toml), NEVER an older one.

## Foundation decisions

- Keep the existing Go monorepo. Bootstrap a Shepherd worktree and provide a reusable Go MCP server template.
- Use the existing architecture in `docs/design.md` and document the headless interface in `docs/design/`. There is no web UI.
- Use an English catalog for new tool descriptions. Stdio has no language prefix or URL routing.
- Generate a stdio entry point, JSON logs on stderr, shared `server_info`, a read-only example tool and its test. Include the server in builds and documentation.
- No database or CI database job. Mock external APIs in tests.
- No preview environments. Provide executable CI artifacts and an automated MCP startup test.
- Isolate tests with private stdio pipes, per-run temporary directories and dynamic loopback ports for API mocks.
- Keep shared SemVer tags. Identify development builds by Git revision. Only a deliberate release tag triggers publishing.

## Verification

This project uses Go for the servers and Python for repository tooling. Run `make bootstrap` in each worktree. Run `make verify` before pushing. Its component commands are:

```bash
make lint
make actionlint
go vet ./...
uv sync --locked
uv run ruff check
uv run ruff format --check
uv run ty check
uv run pytest
uv run vulture
make check-format
make test
make check-docs
make build
```

Use `make new-server NAME=sample-api` to generate a server. Keep `config/env.schema.json` aligned with required and optional settings. Keep descriptions under `locales/en/` and check parity with `uv run pytest scripts/test_bootstrap.py`. Use Conventional Commits. Keep PRs focused and preserve the gateway boundary.

Every UI change ships a light AND dark screenshot next to the matching reference screen from `docs/design`.

## What the guardrails can't catch

- **Fail closed.** Render error/unreachable paths as explicit failures; never let a
  swallowed error, empty result, or zero count masquerade as success. Where a
  swallowed-error lint rule is adopted (see the adopt-list), it catches empty
  `catch {}` / `.catch(() => {})`; every other swallow is still on you.
- **Single source of truth.** Derive counts, totals, and dimensions from the data
  (array length, column count) — never hardcode a magic number that silently drifts.
- **Keep names and comments honest.** When you change a function's behavior, update
  its name, doc comment, and inline comments to match — no stale comment left behind.
