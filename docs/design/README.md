# Headless MCP interface

This is the current implementation contract for the [original Go design](../design.md).
The client or gateway starts one executable and owns its pipes.

| Boundary | Contract |
|---|---|
| `cmd/<slug>-mcp/main.go` | Read environment settings through `pkg/config`, create a server with its binary name and build version, register tools, serve stdio. |
| stdin and stdout | One JSON-RPC message per line. Start with `initialize`, then `notifications/initialized`, then `tools/list` or `tools/call`. No startup banner. |
| stderr | Structured application logs with `slog`. Never log credentials, actor data or tool payloads. A serving error exits nonzero. |
| `pkg/<slug without hyphens>/` | Register business tools here. The example `ping` is read-only, needs no arguments and returns a text item containing `pong`. |
| `pkg/mcputil` | Shared `server_info` returns JSON text including server name, version, UTC build date, runtime, OS and architecture. The version matches the handshake. |
| `locales/en/<key>.txt` | One embedded description per key, beside the Go package that uses it. Keep all locale directories in key parity. Tool identifiers stay stable. |
| External services | Use injected clients and bounded requests. Report failures as tool errors. Authorization and enablement remain gateway responsibilities. |

A local ping cannot establish vendor availability. Before exposing a new integration, replace the example with the intended tools, document the required environment, and verify allowed and denied behavior at the gateway.
