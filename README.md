# Mini Kanban (SpecPulse)

AI-native project management, living PRD/SRS/ADR impact engine, and 6-column Kanban workbench controlled by AI coding agents over **MCP (Streamable HTTP JSON-RPC 2.0)**.

## Features

- **Living Specs & ADR Impact Engine:** Versioned `PRD`/`SRS`/`OVERVIEW` documents, `FR-*` requirement nodes with Gherkin acceptance criteria, and Architecture Decision Records (`ADR-*`). Accepting a superseding ADR blocks active `IN_PROGRESS` work affected by the old decision and automatically spawns `REFACTOR` tasks into `BACKLOG` with inherited `touchedFiles`.
- **FigCraft Mockup Contracts:** Lightweight `MOCK-*` metadata pointing to local FigCraft files (`./designs/*.figcraft` + `figcraft://node/{id}`) and JSON UI state contracts — zero binary blob uploads required.
- **Living ERD Visualizer & API Contracts (`ERD-*` / `API-*`):** Interactive SVG Entity-Relationship Diagram (PK/FK/RLS badges, cardinality connectors, zoom, copyable Mermaid `erDiagram`), breaking column/type drift detection on linked `DONE` tasks, and Living API Contracts completing `MOCK-* <-> API-* <-> ERD-*` inside the Compiled MCP Context Capsule.
- **Agile Scrum, DAG Guards & Metrics:** `EPIC` -> `SPRINT` -> `TASK` hierarchy (max 1 `ACTIVE` sprint per project, goals, dates, capacity points, retrospectives), DFS dependency cycle rejection (`400`), unmet dependency claim/transition guard (`409`), per-task Definition of Done (`dodChecklist`) enforced before `DONE`, Requirement Traceability Matrix (RTM), Burndown/Velocity charts, avg cycle time, and `REFACTOR` ratio.
- **Real-Time Live Board (SSE):** Authenticated `GET /api/projects/{id}/events` with `Last-Event-ID` cursor replay, bounded buffer, `snapshot_required` overflow signal, and 25s heartbeat (zero JWT in URL query strings).
- **6-Column Kanban + `CANCELLED` Archive:** `BACKLOG`, `READY`, `IN_PROGRESS`, `BLOCKED`, `IN_REVIEW`, `DONE`, collapsible `CANCELLED` archive, sprint & assignee filters (`Semua`, `Sprint Aktif`, `Product Backlog`, `Tugas Saya`, `Belum Di-assign`), and live **Compiled MCP Context Capsule** inspector (active `ACCEPTED` ADRs only).
- **Multi-User Team RBAC:** Project-scoped roles (`OWNER`, `ADMIN`, `MEMBER`, `VIEWER`) with last-owner protection and live database authorization checks on access-changing endpoints.
- **Git Commit Sync & `PROGRESS.md` Snapshot:** Deduplicated commit ingestion matching `TASK-*` codes (`mk_synced_commits`), `ADR_OUTDATED` compliance alerts, and secret-free `docs/PROGRESS.md` Markdown export.
- **Scoped MCP API Keys & Per-Project Settings:** Single shared Mini Kanban hub supporting unlimited isolated projects (`project_id`). Each project carries its own `wipLimit`, `figcraftDir`, `requireFigcraftOnUi`, `repoUrl`, `defaultBranch`, `defaultDodTemplate` (auto-inherited on `create_task`), `leaseTtlMinutes`, `customLabels`, RBAC members, and HMAC-hashed `mk_live_<prefix>_<secret>` Bearer keys. Plaintext keys are displayed only once at creation.

## Stack & Structure

The two folders are independent projects (no shared package, no monorepo tool):

| Folder | Stack | Start Here |
| --- | --- | --- |
| `backend/` | Go, Huma v2, pgx v5, PostgreSQL 18, Goose migrations | [Getting started](backend/GETTING-STARTED.md), [README](backend/README.md) |
| `frontend/` | React, TypeScript, TanStack Router/Query/Form, Zod, Vite | [README](frontend/README.md), [API contract](frontend/docs/API-CONTRACT.md) |

## Quickstart (Local Development)

1. **Copy environment templates** (never commit `.env` files):
   - `backend/.env.example` -> `backend/.env`
   - `frontend/.env.example` -> `frontend/.env`
2. **Start PostgreSQL 18** via Docker Compose:
   ```powershell
   docker compose -f backend/compose.yaml up -d postgres
   ```
3. **Run migrations, seed, and start the API** (inside `backend/`):
   ```powershell
   $env:GOWORK = "off"
   go run ./cmd/migrate
   go run ./cmd/seed
   go run ./cmd/api
   ```
   The API listens on `http://localhost:8080`.
4. **Start the frontend** (inside `frontend/`):
   ```powershell
   npm ci
   npm run dev
   ```
   Open `http://localhost:5173` and sign in with the seeded administrator credentials from `backend/.env`.

## MCP Endpoint (`POST /api/mcp`)

Authenticate with `Authorization: Bearer mk_live_<prefix>_<secret>` (project scope is derived strictly from the verified API key — zero `projectId`/`tenantId` arguments are exposed to the LLM).

Available **16 narrow MCP tools**:

1. `get_project_context` — project summary, members, column counts, and active `ACCEPTED` ADRs only
2. `read_spec_document` — read `PRD`/`SRS` docs, `FR-*`, `ADR-*`, `MOCK-*`, `ERD-*`, or `API-*` contracts
3. `propose_or_update_spec` — update living specs/requirements or propose a new `ADR-*`
4. `upsert_mockup` — register/update FigCraft mockup contract metadata
5. `supersede_adr_and_analyze_impact` — preview blast radius (pauses at `HITL_APPROVAL_REQUIRED` unless `approve:adr` scope is granted)
6. `get_kanban_board` — list cards with optional `status`, `taskType`, `assignee`, `sprintCode`, and `epicCode` filters
7. `create_task` — create `BACKLOG`/`READY` card enforcing Definition of Ready, Agile hierarchy, dependencies, and DoD checklist
8. `claim_and_get_task_capsule` — atomically claim a 30-minute lease (enforcing unmet dependencies) and receive the Compiled Execution Capsule
9. `update_task_progress` — transition status with mandatory Implementation Receipt, DoD completion guard, and DAG validation
10. `sync_git_commits` — idempotently sync up to 50 Git commits mentioning `TASK-*` and emit ADR compliance alerts
11. `export_progress_markdown` — generate a secret-free `docs/PROGRESS.md` snapshot
12. `upsert_erd_entity` — create/update living `ERD-*` schema entities with breaking-change drift detection on linked `DONE` tasks
13. `upsert_api_contract` — create/update living `API-*` endpoint contracts linked to `FR-*` and `ERD-*`
14. `manage_scrum_planning` — create/update `EPIC-*` and `SPRINT-*` (enforces max 1 `ACTIVE` sprint per project)
15. `get_traceability_and_metrics` — return live RTM coverage, Sprint Burndown, Velocity, cycle time, and `REFACTOR` ratio
16. `update_project_settings` — update per-project settings (`figcraftDir`, `requireFigcraftOnUi`, `wipLimit`, `repoUrl`, `defaultBranch`, `defaultDodTemplate`, `leaseTtlMinutes`, `customLabels`) strictly scoped to the API key project

## External Database Backups (Outside Git)

Copy `.kanban-local.example.json` to `.kanban-local.json` (gitignored) and point `backupDir` to a folder **outside** the repository (defaults to `%LOCALAPPDATA%\MiniKanban\backups\db`).

```powershell
.\backend\scripts\backup_kanban.ps1
```

The script performs an additive-only `pg_dump`, refuses drive roots and paths inside the Git repository, verifies the dump is non-empty, and prints the exact manual restore command.

## Verification

- Backend (`backend/`): `go vet ./...` and `go test -count=1 ./...`
- Frontend (`frontend/`): `npm run verify` (Prettier, ESLint, Vitest, TypeScript check, Vite build)

## Before Production

- Serve the frontend over HTTPS (the refresh cookie is `httpOnly` and `Secure`).
- Set `TRUST_PROXY_HOPS=1` in `backend/.env` only when the backend port is unreachable directly.
- Set the public frontend origin in `CORS_ORIGINS`.
