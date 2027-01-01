# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Added

- Autotask `list_activity_codes` lists active internal and general activity codes. `create_time_entry` accepts either a ticket or a verified, non-billable internal activity (#33).
- Autotask `search_invoices` supports date filters and newest-first ordering. `get_invoice_file` retrieves PDF or Autotask XML exports (#12).
- Shepherd worktree bootstrap, a Go stdio server generator, a protocol smoke test and local checks mirroring CI.
- Shared Git version metadata in PR artifacts and release tag validation against the changelog.
- Opt-in IT Glue document and password folder reads, recursive counts and document filters for folders, children and archive status (#16, #17).
- Kaseya baseline reviews now record adoption decisions and create one issue per approved task (#11).
- `autotask-contracts-mcp` reports a contract's direct service and bundle quantities for each interval in a month, with dated estimates for current bundle members.
- Autotask `search_contract_services` returns recurring contract line prices and the quantity and period price on a specified date (#3).
- Datto RMM `list_patches` reads patch status for a device or site. Both new reads are opt-in and have a two-role gateway acceptance test.
- A weekly Kaseya catalog and public API comparison opens or updates one review issue for pending differences.
- `mcputil.Actor`, `ActorFromRequest`, `WithActor`/`ActorFromContext` and `WithActorContext` — read the gateway actor from `_meta["logiphys.de/actor"]` (#4)
- `apihelper.WithRequestHeaders` — request-scoped extra headers via context; configured credential headers cannot be overridden
- autotask-mcp: `ImpersonationResourceId` header on create/update/delete when the gateway actor carries an Autotask resource ID; reads never impersonate (#4)

### Changed

- Build the servers with Go 1.27.5 and mcp-go v1.10.0. Discover commands from their entry points.
- autotask-mcp: create tools return the new object's ID as `itemId` in addition to `id` (#4)
- CI jobs run on `${{ vars.CI_RUNNER || 'ubuntu-latest' }}` — the repository variable `CI_RUNNER=lgp-ci` moves CI to the self-hosted runner (Logiphys/ci-infra); the release workflow stays GitHub-hosted
- CI: golangci-lint pinned to v2.11.4, explicit `CGO_ENABLED=1` for `-race`, job timeouts, concurrency cancel for superseded runs
- README and `scripts/check-docs.sh` include `logiphys-ci-mcp` (10 servers, 266 tools)

### Fixed

- Autotask `search_invoices` follows upstream cursors for numbered pages and reports the actual end of the search (#12).
- IT Glue `publish_document` uses the bodyless publish action, supports organization scope and avoids automatic replay (#18).
- logiphys-ci-mcp: close error of the payload tempfile is no longer discarded (errcheck)

## [v1.3.1] - 2026-04-15

### Fixed

- datto-rmm-mcp: `create_quick_job` uses PUT, correct request body shape and job-results URL path

### Changed

- README: datto-network-mcp marked as not yet validated against the live API; references to the non-public gateway repository removed
- `ATTRIBUTION.md` for referenced open-source projects

## [v1.3.0] - 2026-04-09

### Added

- CI docs-consistency check (`scripts/check-docs.sh`) — validates tool counts, server lists, architecture paths, changelog entries, and stale feature references on every push/PR
- `SECURITY.md` — vulnerability reporting policy
- `CODE_OF_CONDUCT.md` — Contributor Covenant 2.1
- GitHub issue templates (bug report, feature request) and PR template
- `.golangci.yml` — explicit linter configuration (errcheck, govet, staticcheck, unused, misspell, etc.)
- `make check-docs` and `make help` targets
- README badges (CI, Release, Go version, License)
- SHA256 checksums in release artifacts

### Changed

- CI pipeline split into parallel jobs (lint, test, docs, build)
- CI build reads server list from Makefile instead of hardcoding
- Go version requirement updated from 1.23+ to 1.26+ across all docs
- README tool count corrected: autotask-mcp 78 → 82, total 254 → 258

### Removed

- Internal planning documents (`docs/plans/`) — not relevant for public release
- `ACCESS_TIER` references from config examples

### Known Issues

- `datto-network-mcp` — implemented but not yet validated against a live Datto Networking API environment; may require endpoint or auth adjustments

### Fixed

- All misspell violations (marshalling → marshaling, cancelled → canceled)
- All remaining errcheck lint violations

## [v1.2.1] - 2026-04-09

### Fixed

- Upgrade golangci-lint action v6 → v7 (Go 1.26 compatibility)
- Add all 9 servers to CI build matrix (was only 4)
- Resolve all errcheck lint violations across production and test code
- Remove unused `addSortingRule` function

## [v1.2.0] - 2026-04-09

### Changed

- **Remove access tier logic from standalone servers** — Access control (GDPR tiers, role-based tool filtering) is now handled by a separate gateway service. All `*_ACCESS_TIER` environment variables and `config.AccessTier()` have been removed.
- Simplified `RegisterTools()` signatures across all 9 servers (no longer accept `tier` parameter)
- Removed `AccessTier` from `ServerInfo`
- Removed `autotask_` prefix from internal tool name mappings

## [v1.1.0] - 2026-04-02

### Changed

- Move backend packages from `internal/` to `pkg/` for external import

## [v1.0.0] - 2026-04-02

### Changed

- Rename module `github.com/Logiphys/lgp-mcp` → `github.com/Logiphys/lgp-mcp-servers`

## [v0.8.0] - 2026-04-02

### Added

- Comprehensive README with all 9 servers and environment variable documentation
- CHANGELOG.md
- Updated config examples for Claude Code and Claude Desktop with all 9 servers
- Updated API quirks documentation covering all 9 servers

### Fixed

- Remove non-existent EDR endpoints (Scans, Jobs, ActivityTraces, ScanHosts, RunExtension)
- Fix IT Glue configuration_interfaces to use nested API path

## [v0.7.2] - 2026-04-02

### Added
- **29 new tools** across 7 servers from full API audit
- Datto BCDR renamed to **Datto Unified Continuity** (`datto-uc-mcp`) reflecting broader API scope
- 5 Direct-to-Cloud (DTC) tools in datto-uc-mcp: list_dtc_assets, get_dtc_asset, list_dtc_rmm_templates, get_dtc_storage_pool, list_dtc_client_assets
- 2 new Datto EDR tools: get_alert_count, get_agent_count
- 10 new IT Glue tools: search_contacts, get_contact, search_locations, get_location, list_configuration_types, list_configuration_statuses, list_password_categories, search_domains, list_expirations, search_configuration_interfaces
- 2 new Datto RMM tools: get_dnet_site_mappings, get_site_network_interfaces
- 2 new Datto Networking tools: get_user_devices, get_reseller_overview
- Enhanced parameters across RocketCyber (connectivity, os, sort, verdict), Datto Backup (order_by, order_direction, version, helix_status), and other servers

### Fixed
- EDR `get_dashboard` now handles array response correctly (was failing with "cannot unmarshal array into map")
- EDR Rules, SuppressionRules, and Extensions use JSON string filter format instead of bracket notation
- Datto UC pagination: `list_agents` and `get_activity_log` use `_perPage` (underscore prefix) as required by API

### Removed
- Old `datto-bcdr-mcp` server (replaced by `datto-uc-mcp`)

## [v0.7.1] - 2026-04-02

### Added
- 5 new MCP servers: Datto EDR, Datto BCDR, Datto Backup, Datto Networking, MyITProcess

## [v0.7.0] - 2026-04-02

### Fixed
- Autotask filter wrapping for nested field queries
- Datto RMM OAuth2 authentication flow
- IT Glue double-wrapped filter parameters
- Server info tool registration

## [v0.6.0] - 2026-04-01

### Added
- CI/CD pipeline, install scripts, configuration infrastructure
- IT Glue, Datto RMM, and RocketCyber MCP servers
- 81 Autotask MCP tools with full PSA coverage

### Infrastructure
- Makefile with cross-compilation support
- Shared resilience middleware (rate limiter, circuit breaker, compactor)
- Common HTTP client, JSON:API parser, pagination utilities
