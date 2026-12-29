# mini-kanban: rules for both folders

Read [backend/AGENTS.md](backend/AGENTS.md) before changing the backend and [frontend/AGENTS.md](frontend/AGENTS.md) before changing the frontend. This file covers only what joins them.

1. **The backend decides.** Validation and permission checks in the frontend are for people. The backend repeats every one of them.
2. **Change both registries together.** Each request has one entry in the backend's endpoint registry and one in `frontend/src/core/api/endpoints.ts`. Method, path, permission, input limits and reply fields must match.
3. **Keep limits equal.** `frontend/src/core/api/schemas.ts` repeats the backend's limits. Update it, its tests and `frontend/docs/API-CONTRACT.md` in the same change.
4. **Keep the folders independent.** Do not import across them or add a shared package.
5. **Never move the refresh token into JavaScript.** It stays in the `httpOnly` cookie. The access token stays in memory.
6. **Verify both sides.** Run the backend's checks, then `npm run verify` in `frontend/`.

## Mini Kanban MCP, `docs/PROGRESS.md`, and External Backups

- **MCP Endpoint:** `POST /api/mcp` (Streamable HTTP JSON-RPC 2.0, authenticated via project-scoped `Authorization: Bearer mk_live_<prefix>_<secret>`). Exposes 23 narrow tools; never add `projectId` or `tenantId` arguments to LLM-facing tool schemas. One shared Mini Kanban hub hosts multiple isolated projects (`project_id`, `figcraftDir`, `defaultDodTemplate`, `leaseTtlMinutes`, `wipLimit`, `policyProfile`, `batchPolicy`, `columnConfig`).
- **Role Boundaries:** `OWNER` and `ADMIN` manage members, API keys, and ADR acceptance; `MEMBER` edits specs/mockups/tasks; `VIEWER` is read-only.
- **Snapshot:** Generate `docs/PROGRESS.md` via `GET /api/projects/{id}/progress-md` or MCP tool `export_progress_markdown`. Snapshots must never include API keys, passwords, tokens, or `.env` values.
- **Backups Outside Git:** Copy `.kanban-local.example.json` to `.kanban-local.json` (gitignored) and point `backupDir` outside the repository (default `%LOCALAPPDATA%\MiniKanban\backups\db`). Run `.\backend\scripts\backup_kanban.ps1` for additive-only `pg_dump` backups. Never store database dumps or `.env` inside Git.
