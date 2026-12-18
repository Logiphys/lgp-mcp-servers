# LGP MCP Servers

[![CI](https://github.com/Logiphys/lgp-mcp-servers/actions/workflows/ci.yml/badge.svg)](https://github.com/Logiphys/lgp-mcp-servers/actions/workflows/ci.yml)
[![Release](https://github.com/Logiphys/lgp-mcp-servers/actions/workflows/release.yml/badge.svg)](https://github.com/Logiphys/lgp-mcp-servers/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Logiphys/lgp-mcp-servers)](https://golang.org)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Go monorepo for Logiphys MCP (Model Context Protocol) servers. Provides Claude with structured access to IT service management, security, backup, and documentation platforms used at [Logiphys Datensysteme GmbH](https://logiphys.de).

**275 tools** across **11 MCP servers**, built as single-binary deployments. Six read tools require an explicit opt-in.

## Servers

| Server | Platform | Tools | Description |
|--------|----------|------:|-------------|
| `autotask-mcp` | [Autotask PSA](https://www.datto.com/products/autotask-psa) | 84 | Tickets, companies, contacts, projects, billing, time entries, service calls, quotes, invoices, opt-in contract service lines |
| `autotask-contracts-mcp` | Autotask PSA | 2 | Monthly contract service and bundle quantities (read-only) |
| `datto-rmm-mcp` | [Datto RMM](https://www.datto.com/products/rmm) | 56 | Remote monitoring & management — devices, sites, alerts, jobs, audit, variables, opt-in patch inventory |
| `itglue-mcp` | [IT Glue](https://www.itglue.com) | 35 | IT documentation — organizations, configurations, passwords, contacts, domains, expirations |
| `datto-edr-mcp` | [Datto EDR](https://www.datto.com/products/edr) | 21 | Endpoint detection & response — agents, alerts, rules, extensions, quarantine, isolation |
| `datto-uc-mcp` | [Datto Unified Continuity](https://www.datto.com/products/unified-continuity) | 20 | BCDR appliances, SaaS Protection, Direct-to-Cloud backup, activity logs |
| `rocketcyber-mcp` | [RocketCyber](https://www.rocketcyber.com) | 13 | Managed SOC — agents, events, incidents, firewalls, suppression rules |
| `datto-network-mcp` | [Datto Networking](https://www.datto.com/products/networking) | 13 | Network devices, clients, WAN usage, application visibility — **not yet validated against live API** |
| `datto-backup-mcp` | [Datto Backup](https://www.datto.com/products/backup) | 12 | Backup appliances, assets, alerts, customers, endpoint & SaaS backup |
| `myitprocess-mcp` | [MyITProcess](https://www.myitprocess.com) | 11 | vCIO — clients, reviews, findings, initiatives, recommendations |
| `logiphys-ci-mcp` | Logiphys corporate identity (lgp-ci skill) | 8 | Branded PDF documents — offers, reports, letters, concepts, delivery notes, dunning letters |

## Shepherd bootstrap

Install Go 1.27.5, Git, Make, a C compiler for the race detector and uv. In each worktree run:

```bash
make bootstrap    # install locked tools and worktree-local hooks, build all servers
make verify       # run local CI checks, including a temporary server over stdio
make version      # show the Git version used by builds
```

To add a server, run `make new-server NAME=sample-api` and then `make build-sample-api-mcp`.
The generated server accepts MCP requests over stdio without credentials. It exposes read-only `ping` and `server_info`.
See [contributing](CONTRIBUTING.md), the [PRD and release policy](docs/prd.md) and the [headless design](docs/design/README.md).

## Quick Start

### Prerequisites

- Go 1.27.5+
- API credentials for the platforms you want to connect

### Build

```bash
make build                # Build all servers for current platform
make build-all            # Cross-compile for macOS (arm64/amd64) + Windows
make build-autotask-mcp   # Build a single server
```

Binaries are output to `dist/`.

### Install

Copy the built binaries to a location on your PATH:

```bash
cp dist/*-mcp /usr/local/bin/
```

### Configure

Each server is configured via environment variables. Add them to your Claude Code or Claude Desktop configuration.

**Claude Code** (`~/.claude/settings.json`):

```json
{
  "mcpServers": {
    "autotask-mcp": {
      "command": "autotask-mcp",
      "env": {
        "AUTOTASK_USERNAME": "api-user@company.com",
        "AUTOTASK_SECRET": "your-api-secret",
        "AUTOTASK_INTEGRATION_CODE": "your-integration-code"
      }
    }
  }
}
```

See `config/` for configuration examples of the API servers. See [CONTRIBUTING](CONTRIBUTING.md) for development guidelines.

## Access Control

Access control (role-based tool filtering, GDPR/privacy tiers) is handled by a separate gateway service. The standalone servers expose their registered tools. The gateway enforces which tools are available per user. For the new patch and contract reads, configure the gateway tiers before enabling the tools. [Production rollout and live acceptance](docs/kaseya-read-pilot.md#live-rollout-on-the-existing-gateway)

### Gateway actor and Autotask impersonation

The gateway passes the person behind each `tools/call` in `_meta["logiphys.de/actor"]` as `{"user", "channel", "autotask_resource_id"}` (only known fields; client-supplied values are stripped by the gateway). Servers read it with `mcputil.ActorFromRequest` or, inside handlers wrapped by `mcputil.WithActorContext`, with `mcputil.ActorFromContext`.

The autotask-mcp server sends the `ImpersonationResourceId` header on write calls (create, update, delete) when `autotask_resource_id` is present, so Autotask attributes the change to that resource instead of the API user. Read calls never impersonate; without an actor the behavior is unchanged. Create tools return the new object's ID as `itemId` (plus `id` for compatibility). Actor data is not logged.

## Server Details

### autotask-mcp

Connects to the [Autotask PSA REST API](https://autotask.net/help/DeveloperHelp/Content/APIs/REST/REST_API_Home.htm). Covers the full PSA workflow: tickets, companies, contacts, projects, billing items, time entries, quotes, service calls, expenses, and configuration items.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `AUTOTASK_USERNAME` | Yes | API user email |
| `AUTOTASK_SECRET` | Yes | API secret |
| `AUTOTASK_INTEGRATION_CODE` | Yes | Integration tracking code |
| `AUTOTASK_BASE_URL` | No | Override API base URL |
| `AUTOTASK_ENABLE_CONTRACT_SERVICES` | No | Set to `true` to register `search_contract_services` for dated quantities and prices. Off by default. |

### autotask-contracts-mcp

With a personal gateway key, use the existing company and contract searches to find a contract ID. Call `autotask_contracts_get_service_month` with a contract and month, for example `{"contractID":7,"month":"2026-04"}`. Each period has inclusive UTC dates, direct quantities per contract line and service, and quantities per bundle line. Gaps represent periods without returned unit records.

Whenever a period has a nonzero bundle quantity, `serviceTotalsComplete` is false and affected `totalUnits` are null. `currentCatalogEstimates` shows the period's bundle quantity for each current member, with `catalogReadAt` identifying the lookup time. Historical bundle acceptance requires a readable dated membership source or explicit acceptance of the limited report. [Autotask membership fields](https://autotask.net/help/developerhelp/Content/APIs/REST/Entities/ServiceBundleServicesEntity.htm)

Run the dedicated binary with the same Autotask account and base URL as the gateway backend. Register it as `autotask-contracts` with prefix `autotask_contracts`. Grant that server at tier 1 to Administrators and Sales. Existing personal keys require the corresponding server grant. Its business reads use `Contracts`, `ContractServiceUnits`, `ContractServiceBundleUnits`, `Services`, `ServiceBundles` and `ServiceBundleServices`. [Gateway server configuration example](config/autotask-contracts.gateway.yaml.example)

### itglue-mcp

Connects to the [IT Glue API](https://api.itglue.com/developer/). Manages IT documentation: organizations, configurations, passwords, documents, flexible assets, contacts, locations, domains, and expirations.

| Environment Variable | Required | Default | Description |
|---------------------|----------|---------|-------------|
| `ITGLUE_API_KEY` | Yes | | API key (starts with `ITG.`) |
| `ITGLUE_REGION` | No | `us` | API region (`us` or `eu`) |
| `ITGLUE_BASE_URL` | No | | Override API base URL |
| `ITGLUE_ENABLE_FOLDER_READS` | No | `false` | Set to `true` for folder navigation and expanded document filters after configuring tier 2. |

**Gateway rollout.** Merge the [tier assignments](config/itglue.gateway.yaml.example) into the effective server config before enabling the flag. Keep existing grants and stricter rules. The example moves document search, detail and sections to tier 2 alongside the four folder tools. This removes basic-role access to those document reads. Leave the flag off where tier 1 must retain the original search. The gateway authorizes whole tools. The backend uses the configured API key, so confirm the allowed roles may see its organization scope. Restart and check visibility and direct calls for both roles. Disable the flag before reverting tiers.

**Navigation.** All four new reads require numeric `organization_id`. Use `list_document_folders` or `list_password_folders` with optional `parent_id` (omit for all, 0 for root, positive for direct children) and `page_number` / `page_size` (defaults 1 / 50). Use `get_document_folder` or `get_password_folder` with `id` for detail. Results contain folder metadata and recursive counts visible to the API credential. Password values and the unfiltered direct password count are excluded.

**Documents.** With the flag enabled, `search_documents` accepts e.g. `{"organization_id":7,"all_folders":true,"archived":false}`. Use `document_folder_id` for one folder instead. Set `document_id` to 0 to exclude children or a positive parent ID alone to list its children. Omitting `archived` includes both states. The default remains a root query. [Document filters](docs/api-quirks.md#document-listing----root-vs-folder-documents) · [IT Glue REST reference](https://api.itglue.com/developer/)

`get_document` returns the provider's ordered sections including HTML when present. Tier 3 `publish_document` takes `document_id` and optional `organization_id`. It calls the dedicated publish action once. The API key is the publisher. After an ambiguous failure check the document before retrying. Verify visibility, timestamp and attribution on a disposable draft before production rollout.

### datto-rmm-mcp

Connects to the [Datto RMM API](https://rmm-api-d.datto.com/). Full remote monitoring coverage: devices, sites, alerts, jobs, audit data, variables, components, and user management.

| Environment Variable | Required | Default | Description |
|---------------------|----------|---------|-------------|
| `DATTO_API_KEY` | Yes | | API key |
| `DATTO_API_SECRET` | Yes | | API secret |
| `DATTO_PLATFORM` | No | `merlot` | Platform region (merlot, pinotage, concord, vidal, zinfandel, syrah) |
| `DATTO_BASE_URL` | No | | Override API base URL |
| `DATTO_ENABLE_PATCH_READS` | No | `false` | Set to `true` to register `list_patches` for one device or site. |

### rocketcyber-mcp

Connects to the [RocketCyber API](https://api-eu.rocketcyber.com/v3/docs). Managed SOC platform: agents, security events, incidents, firewalls, Defender status, and suppression rules.

| Environment Variable | Required | Default | Description |
|---------------------|----------|---------|-------------|
| `ROCKETCYBER_API_KEY` | Yes | | API Bearer token |
| `ROCKETCYBER_REGION` | No | `us` | API region (`us` or `eu`) |
| `ROCKETCYBER_BASE_URL` | No | | Override API base URL |

### datto-uc-mcp

Connects to the [Datto Unified Continuity API](https://api.datto.com/v1/). Covers BCDR appliances, SaaS Protection (M365/Google Workspace), Direct-to-Cloud backup, and activity reporting.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `DATTO_UC_PUBLIC_KEY` | Yes | API public key |
| `DATTO_UC_SECRET_KEY` | Yes | API secret key |
| `DATTO_UC_BASE_URL` | No | Override API base URL |

### datto-edr-mcp

Connects to the [Datto EDR (Infocyte) LoopBack API](https://docs.infocyte.com). Endpoint detection & response: agents, alerts, detection rules, suppression rules, extensions, quarantined files, and host isolation.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `DATTO_EDR_API_KEY` | Yes | API access token |
| `DATTO_EDR_BASE_URL` | Yes | Instance URL (e.g. `https://yourorg.infocyte.com`) |

### datto-backup-mcp

Connects to the [Datto Backup API](https://backup-api.datto.com/). Manages backup appliances, protected assets, alerts, customers, endpoint backup, and SaaS backup domains.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `DATTO_BACKUP_CLIENT_ID` | Yes | OAuth2 client ID |
| `DATTO_BACKUP_CLIENT_SECRET` | Yes | OAuth2 client secret |
| `DATTO_BACKUP_BASE_URL` | No | Override API base URL |

### datto-network-mcp

Connects to the [Datto Networking (DNA) API](https://api.dna.datto.com). Network device management: access points, switches, routers, client overview, WAN usage, and application visibility.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `DATTO_NETWORK_PUBLIC_KEY` | Yes | API public key |
| `DATTO_NETWORK_SECRET_KEY` | Yes | API secret key |
| `DATTO_NETWORK_BASE_URL` | No | Override API base URL |

### myitprocess-mcp

Connects to the [MyITProcess API](https://api.myitprocess.com). Virtual CIO platform: clients, reviews, meetings, findings, initiatives, and recommendations.

| Environment Variable | Required | Description |
|---------------------|----------|-------------|
| `MYITPROCESS_API_KEY` | Yes | API key |

### logiphys-ci-mcp

Renders Logiphys-branded PDF documents (Angebot, Bericht, Brief, Konzept, Lieferschein, Mahnung) by running the Python scripts of the internal `lgp-ci` skill (Git submodule `external/logiphys-marketplace`, access restricted to Logiphys). The `version` tool reports the embedded skill SHA and tag for audit purposes. Requires Python 3 with the skill's dependencies.

| Environment Variable | Required | Default | Description |
|---------------------|----------|---------|-------------|
| `LOGIPHYS_CI_SKILL_DIR` | No | `<bin>/../skills/lgp-ci`, then `<bin>/../skills/logiphys-ci`, then the submodule path | Skill root (contains `scripts/`, `assets/`) |
| `LOGIPHYS_CI_PYTHON_BIN` | No | `python3` | Python interpreter |
| `LOGIPHYS_CI_OUTPUT_DIR` | No | OS temp dir | Directory for intermediate files |

## Architecture

```
pkg/resilience/        Rate limiter, circuit breaker, response compactor
pkg/apihelper/         HTTP client, JSON:API parser, OAuth2, pagination
pkg/mcputil/           MCP response helpers, annotations, formatters
pkg/config/            Environment variable loading

pkg/autotask/          Autotask PSA logic (tickets, billing, projects)
pkg/autotaskcontracts/ Monthly contract service and bundle quantities
pkg/itglue/            IT Glue logic (documentation, passwords, configs)
pkg/dattormm/          Datto RMM logic (devices, sites, alerts, jobs)
pkg/rocketcyber/       RocketCyber logic (SOC events, incidents, agents)
pkg/dattouc/           Datto Unified Continuity logic (BCDR, SaaS, DTC)
pkg/dattoedr/          Datto EDR logic (detection, response, quarantine)
pkg/dattobackup/       Datto Backup logic (appliances, assets, alerts)
pkg/dattonetwork/      Datto Networking logic (devices, clients, WAN)
pkg/myitprocess/       MyITProcess logic (reviews, findings, initiatives)
pkg/logiphysci/        Logiphys CI documents (PDF rendering via lgp-ci skill)

cmd/autotask-mcp/      Binary entry points (one per server)
cmd/autotask-contracts-mcp/
cmd/itglue-mcp/
cmd/datto-rmm-mcp/
cmd/rocketcyber-mcp/
cmd/datto-uc-mcp/
cmd/datto-edr-mcp/
cmd/datto-backup-mcp/
cmd/datto-network-mcp/
cmd/myitprocess-mcp/
cmd/logiphys-ci-mcp/
```

All servers share a resilience middleware stack (rate limiting, circuit breaker, response compaction) and common HTTP client utilities. Each server is a standalone binary communicating over stdio using the [MCP protocol](https://modelcontextprotocol.io).

## Development

```bash
make test          # Run all tests with race detection
make lint          # Run golangci-lint
make test-cover    # Generate coverage report
```

Requires Go 1.27.5+ and [golangci-lint](https://golangci-lint.run/).

The weekly Kaseya review compares public MCP tools, releases and selected product API documentation with a reviewed inventory. After review, GitHub Actions files one implementation issue per approved task. [Weekly review workflow](docs/kaseya-read-pilot.md#weekly-kaseya-review) · [Nine-product comparison](docs/kaseya-mcp-comparison.md)

## License

MIT — see [LICENSE](LICENSE).
