# 0001 — Foundation for Go MCP servers

Accepted on 2026-12-18.

## Foundation decisions

- Keep the existing Go monorepo. Bootstrap a Shepherd worktree and provide a reusable Go MCP server template.
- Use the existing architecture in `docs/design.md` and document the headless interface in `docs/design/`. There is no web UI.
- Use an English catalog for new tool descriptions. Stdio has no language prefix or URL routing.
- Generate a stdio entry point, JSON logs on stderr, shared `server_info`, a read-only example tool and its test. Include the server in builds and documentation.
- No database or CI database job. Mock external APIs in tests.
- No preview environments. Provide executable CI artifacts and an automated MCP startup test.
- Isolate tests with private stdio pipes, per-run temporary directories and dynamic loopback ports for API mocks.
- Keep shared SemVer tags. Identify development builds by Git revision. Only a deliberate release tag triggers publishing.

## Consequences

The gateway owns network transport and access policy. A new process can be tested locally without a gateway or vendor credentials. The example ping measures local request handling only. Each worktree installs its own hooks. Changes to tool contracts follow the shared release policy in [the PRD](../prd.md).
