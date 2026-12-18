# Product requirements — Shepherd bootstrap for LGP MCP servers

## Problem and audience

A maintainer or Shepherd agent adding a server currently has to copy an integration, synchronize multiple lists and discover how to test the binary. A build from a pull request can report `dev` even though a release build contains a Git version. Operators need the same identity from the MCP handshake and the running tool.

## Outcome

From a clean checkout, a contributor can install the local checks, create a working Go stdio server without secrets, and validate it before opening a PR. Operators can trace a binary to the repository revision. Existing servers retain their identifiers and gateway contracts.

## Acceptance criteria

| Scenario | Observable result |
|---|---|
| Run `make bootstrap` twice in a Shepherd worktree | Locked dependencies resolve, worktree-local hooks are active and every discovered executable builds in `dist/`. Other worktrees keep their hooks. |
| Run `make new-server NAME=sample-v2` | Creates `cmd/sample-v2-mcp`, `pkg/samplev2`, an English tool description and a Go test. The README table and totals agree with the code. Native and cross-builds discover the new command. |
| Supply a path, invalid slug, existing command or conflicting package | Exit nonzero before replacing any existing source or README entry. |
| Start the generated binary on private pipes | Initialization reports its binary name and version. Tool discovery lists read-only `ping` and `server_info`. Calling them returns `pong` and verifiable build metadata. EOF terminates the process successfully. |
| Run `make verify` in parallel checkouts | Local lint, type checks, race tests, unused-code checks, catalog and configuration checks, workflow validation, documentation and builds pass independently. No production service or private submodule is needed. |
| Change a catalog key or environment declaration without its counterpart | Pre-push and CI fail. CI also scans dependency changes and builds downloadable macOS and Windows binaries. |
| Release a reviewed revision | Only an explicit stable tag with a matching changelog heading publishes binaries and SHA-256 checksums. |

## Versioning and rollout

One `vMAJOR.MINOR.PATCH` tag covers the repository. Increment major for incompatible tool contracts, minor for compatible additions, patch for compatible fixes. Keep changes under `[Unreleased]` until release preparation. A maintainer moves the notes to a dated `## [vX.Y.Z]` section, merges through review, then pushes the matching tag on the approved commit. Retain the previous verified artifacts for rollback.

`make version` prints the Git description used by the build. Between tags it includes a commit identifier and, for tracked local edits, a dirty marker. A source tree without Git metadata falls back to `dev`. The MCP protocol revision and the optional marketplace skill version are independent.

## Boundaries

This bootstrap adds no production integration, live credentials, database, web UI, preview deployment, gateway configuration or automatic release on merge. The generated example is a starting point for a reviewed integration. No example server is shipped by this change.

See the [foundation decisions](decisions/0001-foundation.md), [stdio contract](design/README.md) and [contributor workflow](../CONTRIBUTING.md).
