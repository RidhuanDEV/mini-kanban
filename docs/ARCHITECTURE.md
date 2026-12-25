# System Architecture, Go + React Refactor Blueprint, PostgreSQL Schema & Free-Tier Cloud Hosting
**Proyek: Mini Kanban (SpecPulse — AI-Native MCP Project Management & Living ADR Engine)**

- **Tahap SDLC:** `Stage 2B — System Architecture & Database Design (/shadow-architect + supabase-postgres-best-practices)`
- **Stack Resmi Pilihan Monarch:**
  - **Generator Awal:** `npx create-ridhuan-backend@latest mini-kanban --template golang --frontend react --database postgresql --mode docker --yes`
  - **Backend:** `Go (Golang)` Modular Monolith (`net/http` / router bawaan template + `jackc/pgx/v5` `pgxpool` + Streamable HTTP MCP JSON-RPC 2.0 handler + SSE broadcaster)
  - **Frontend:** `React + TypeScript` SPA (mengikuti token semantik `docs/UX_WIREFRAMES.md` & standar `antislop-ui`)
  - **Database Utama:** `Supabase PostgreSQL 16+` (`Topologi B` pilihan Monarch — ACID Relational + Traceability Graph + RLS Lockdown pada skema `public`)
  - **Mockup Storage (`Zero Cloud Blob`):** **Native FigCraft Local MCP (`./designs/*.figcraft` + `figcraft://node/{id}`)** ditambah metadata kontrak 5-State UI & opsi snapshot JSON `.figcraft` ringan langsung di PostgreSQL (tanpa perlu Cloudflare R2 pada MVP!)

---

## 1. Jawaban Arsitektur Hosting: Apakah Google Cloud Free Tier Bisa Hosting Database Sendiri?

**Jawaban Singkat & Jujur (`[EVIDENCE: GCP Always-Free Tier Policy]`): BISA, dengan memilih produk GCP yang tepat!**

Perlu dibedakan dua layanan di Google Cloud agar Monarch tidak terkena tagihan tak terduga:
1. **GCP Cloud SQL (Managed PostgreSQL) -> TIDAK Gratis Selamanya:** Cloud SQL hanya gratis selama masa kredit *Free Trial* 90 hari; setelah itu instans terkecil (`db-f1-micro`) berbiaya sekitar `\$9–\$15/bulan`. **Jangan pakai Cloud SQL jika targetnya Free Tier jangka panjang.**
2. **GCP Compute Engine `e2-micro` (`1 GB RAM`, `2 shared vCPU`, `30 GB Standard Persistent Disk`, region `us-west1` / `us-central1` / `us-east1`) -> GRATIS SELAMANYA (`Always-Free \$0/bulan`)!**
   - Karena Monarch memilih **Go (`golang`)** untuk backend (binary Go hanya memakan **`~20–35 MB RAM`**) dan **React SPA** (hanya file statis yang disajikan Caddy/Nginx/Go `embed.FS` dengan **`~10 MB RAM`**), maka **PostgreSQL 16 dapat di-host langsung di dalam VM `e2-micro` yang sama** dengan sangat nyaman!
   - Untuk menyimpan data login, hash API key MCP, teks Markdown PRD/SRS/ADR, dan ribuan kartu Kanban, ukuran datanya sangat kecil (teks murni: `10.000` tiket + `500` revisi dokumen hanya `< 50 MB`!).

### Perbandingan 2 Topologi `\$0 / Bulan` (Kode Go 100% Kompatibel untuk Keduanya!)

| Dimensi | Topologi A (Recommended Utama): **GCP `e2-micro` All-in-One + Cloudflare R2** | Topologi B (Zero-VM Maintenance): **GCP Cloud Run + Supabase Free Postgres + Cloudflare R2** |
| :--- | :--- | :--- |
| **Compute (Go + React)** | VM `e2-micro` (Caddy Auto-HTTPS + Go Binary + Static React) | GCP Cloud Run (`Always-Free` 2 juta req/bln, *scale-to-zero*) + Cloudflare Pages untuk React |
| **Database PostgreSQL** | **PostgreSQL 16 di dalam `e2-micro`** (`30 GB` disk, dituning `shared_buffers=192MB`, `max_connections=25`, + `1 GB` swap) | **Supabase Free Tier PostgreSQL** (`500 MB` database gratis, dikelola lewat MCP `@supabase`) |
| **Penyimpanan Gambar Mockup & Backup** | **Cloudflare R2 (`10 GB` gratis, `\$0` egress)** — menjaga disk `30 GB` VM tetap kosong & menghemat kuota egress `1 GB/bln` GCP! | **Cloudflare R2 (`10 GB` gratis, `\$0` egress)** untuk gambar `MOCK-*` |
| **Kelebihan Utama** | **DB tidak pernah *auto-pause***, koneksi SSE & MCP selalu hangat (`0ms` cold start), latensi Go <-> DB `< 0.2ms` via localhost! | Nol perawatan OS Linux / patch VM; backup dasar ditangani Supabase. |
| **Trade-off yang Perlu Diketahui** | Wajib pasang *cron nightly `pg_dump`* otomatis ke bucket Cloudflare R2 agar jika disk VM rusak, data aman (`RPO <= 24h` / WAL `<= 15m`). | Proyek Supabase Free Tier otomatis *pause* jika tidak ada aktivitas selama `7 hari` berturut-turut, dan Cloud Run punya *cold start* `~300–600ms` (sangat cepat di Go). |

> **Rekomendasi Shadow Army:** Rancang aplikasi Go menggunakan variabel lingkungan standar `DATABASE_URL` dan `R2_S3_ENDPOINT`. Untuk pemakaian harian bersama AI agent, **Topologi A (`GCP e2-micro` + `Cloudflare R2` untuk file Mockup & backup DB)** memberi performa tercepat tanpa cold-start maupun *7-day database pause*; sementara **Topologi B (`Cloud Run` + `@supabase` + `@cloudflare R2`)** siap dipakai kapan saja tanpa mengubah satu baris kode pun!

### Anggaran Memori (`RAM Budget`) pada GCP `e2-micro` (`1.024 MB RAM` + `1.024 MB Swap`)
| Komponen Proses | Alokasi RAM | Konfigurasi Kunci |
| :--- | :---: | :--- |
| Linux Kernel & Systemd (Ubuntu Minimal / Debian 12) | `~140 MB` | Tanpa snapd / GUI bloat |
| Caddy v2 Reverse Proxy (Auto Let's Encrypt TLS + Static React) | `~35 MB` | `X-Accel-Buffering: no` untuk SSE & `/api/mcp` |
| Go Modular Monolith (`mini-kanban-api`) | `~45 MB` | `GOMEMLIMIT=180MiB`, `pgxpool` `MaxConns=10` |
| PostgreSQL 16 | `~260 MB` | `shared_buffers=192MB`, `work_mem=4MB`, `maintenance_work_mem=32MB`, `max_connections=25` |
| **Total Pemakaian Aktif** | **`~480 MB`** | **Sisa Headroom `~544 MB` RAM bebas (< 50% utilisasi!)** |

---

## 2. Diagram Arsitektur Deployment (`C4 Container — Go + React + Postgres + R2`)

```mermaid
flowchart LR
  subgraph Users["Human & AI Clients"]
    Browser["Browser Monarch (React SPA)"]
    McpAgent["AI Coding Agent (Antigravity / Gemini / Claude CLI)"]
  end

  subgraph GCP["Google Cloud Always-Free (e2-micro VM atau Cloud Run)"]
    Caddy["Caddy Reverse Proxy (TLS 1.3 + Static React Build)"]
    GoApp["Go Modular Monolith (/api/v1 REST, /api/v1/events SSE, /api/mcp JSON-RPC)"]
    PG[("PostgreSQL 16 (Local VM atau Supabase via DATABASE_URL)")]
  end

  subgraph CF["Cloudflare Free Tier (@cloudflare MCP)"]
    R2[("Cloudflare R2 Bucket: mini-kanban-assets (Mockup PNG/SVG + Nightly pg_dump)")]
  end

  Browser -->|"HTTPS (Cookie HttpOnly)"| Caddy
  McpAgent -->|"HTTPS POST /api/mcp (Bearer mk_live_...)"| Caddy
  Caddy -->|"Reverse Proxy"| GoApp
  GoApp -->|"pgxpool ACID TX"| PG
  GoApp -->|"S3 Presigned PUT/GET"| R2
  Browser -->|"Direct Upload/View Mockup via Presigned URL (0 GCP Egress!)"| R2
```

---

## 3. Rencana Refactor Template `create-ridhuan-backend` (`Go + React + PostgreSQL`)

Saat tahap implementasi disetujui, proyek diinisialisasi menggunakan perintah resmi Monarch:
```powershell
npx create-ridhuan-backend@latest . --template golang --frontend react --database postgresql --mode docker --yes
```

### Peta Refactor (`Keep` vs `Quarantine/Cleanup` vs `Add`)
> **Catatan Keselamatan File (Aturan Global Monarch):** Saat merapikan contoh CRUD bawaan template, **dilarang menjalankan hapus rekursif buta (`rm -rf` / `Remove-Item -Recurse`)**. Kita akan menampilkan daftar path absolut file contoh yang tidak terpakai dan memindahkannya secara terukur setelah konfirmasi Monarch.

| Bagian Template `create-ridhuan-backend` | Keputusan Refactor | Alasan Teknis |
| :--- | :--- | :--- |
| **Keep (Pertahankan & Perkuat)** | Struktur `backend/` (Go config, env loader, structured logger JSON, HTTP server graceful shutdown, middleware CORS/recovery, koneksi PostgreSQL & migrasi, `Dockerfile` multi-stage) + `frontend/` (Vite + React + TypeScript + router/fetcher). | Sudah teruji dan menghemat waktu setup boilerplate dasar. |
| **Replace / Quarantine (Ganti Contoh Bawaan)** | Contoh entitas/endpoint CRUD sampel bawaan template (mis. `items`/`todos`/`users` demo sederhana atau JWT `localStorage` bila ada). | Diganti dengan autentikasi **Session Cookie `HttpOnly` (`ADR-008`)** untuk manusia + **Scoped API Key `mk_live_`** untuk endpoint MCP, serta modul domain `Mini Kanban`. |
| **Add (Modul Domain Baru di `backend/internal/modules/`)** | 1. `auth` (Login manusia, Cookie session, CRUD & hash `SHA-256`/pepper API Key MCP, instant revocation)<br>2. `workspace` (Workspace & Multi-Project isolation)<br>3. `spec` (Living PRD/SRS, `spec_versions`, ekstraksi `requirement_nodes`, integrasi presigned URL `Cloudflare R2` untuk `mockup_artifacts`)<br>4. `adr` (Siklus hidup ADR + **ACID Blast-Radius & Auto-Backlog Refactor Spawner**)<br>5. `kanban` (Sprints, Tasks, DoR/DoD guard, 30m Agent Lease, `task_implementation_receipts`, SSE Hub)<br>6. `mcp` (JSON-RPC 2.0 Streamable HTTP handler `/api/mcp` untuk 7 *Narrow Tools* + Compiled Context Capsule `<= 32 KB`)<br>7. `audit` (Append-only `agent_audit_logs` dengan redaksi secret). | Setiap modul memiliki kontrak `PublicService` sendiri tanpa *cross-module table write* liar. |

---

## 4. Skema Database PostgreSQL 16 (`supabase-postgres-best-practices` Compliant)

Prinsip yang diterapkan:
- **Primary Keys:** `bigint generated always as identity` untuk lokalitas B-Tree optimal & nol fragmentasi indeks (`schema-primary-keys`), dipasangkan dengan kode bisnis terbaca manusia (`PRJ-01`, `ADR-008`, `TASK-40`) yang memiliki constraint `UNIQUE (project_id, code)`.
- **Tipe Data:** `text` + `check` constraint (bukan `varchar(n)` artifisial), `timestamptz` untuk seluruh kolom waktu (`schema-data-types`), dan `integer` `version` untuk *Optimistic Concurrency Control*.
- **Indeks:** Seluruh kolom *Foreign Key* memiliki indeks eksplisit (`schema-foreign-key-indexes`), ditambah **Partial Indexes** untuk query panas MCP (`api_keys` aktif, `adrs` berstatus `ACCEPTED`, dan `tasks` dengan lease aktif — `query-partial-indexes`).
- **Pooling Compatibility:** Jika memakai Supabase Transaction Pooler (`:6543`), `pgx` disetel ke `QueryExecModeSimpleProtocol` agar bebas konflik *named prepared statements* (`conn-prepared-statements`).

```sql
-- 1. Users & Human Web Sessions (Cookie HttpOnly)
create table users (
  id bigint generated always as identity primary key,
  email text not null unique check (char_length(email) <= 320),
  password_hash text not null,
  display_name text not null check (char_length(display_name) between 1 and 120),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

create table user_sessions (
  id bigint generated always as identity primary key,
  user_id bigint not null references users(id) on delete cascade,
  token_hash text not null unique,
  expires_at timestamptz not null,
  revoked_at timestamptz,
  created_at timestamptz not null default now()
);
create index user_sessions_user_id_idx on user_sessions (user_id);
create index user_sessions_active_token_idx on user_sessions (token_hash) where revoked_at is null;

-- 2. Workspaces & Projects (Multi-Project Ready per Q-01)
create table workspaces (
  id bigint generated always as identity primary key,
  slug text not null unique check (slug ~ '^[a-z0-9-]{2,64}$'),
  name text not null check (char_length(name) between 1 and 120),
  owner_user_id bigint not null references users(id) on delete restrict,
  created_at timestamptz not null default now()
);
create index workspaces_owner_user_id_idx on workspaces (owner_user_id);

create table projects (
  id bigint generated always as identity primary key,
  workspace_id bigint not null references workspaces(id) on delete cascade,
  code text not null check (code ~ '^[A-Z0-9-]{2,20}$'),
  name text not null check (char_length(name) between 1 and 140),
  description text not null default '',
  wip_limit integer not null default 3 check (wip_limit between 1 and 50),
  next_task_seq integer not null default 1,
  next_adr_seq integer not null default 1,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (workspace_id, code)
);
create index projects_workspace_id_idx on projects (workspace_id);

-- 3. Project-Scoped MCP API Keys (FR-AUTH-001)
create table api_keys (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  created_by_user_id bigint not null references users(id) on delete restrict,
  name text not null check (char_length(name) between 1 and 100),
  key_prefix text not null unique check (key_prefix ~ '^mk_live_[a-zA-Z0-9]{8}$'),
  secret_hash text not null,
  scopes jsonb not null default '["read:specs","read:tasks"]'::jsonb,
  expires_at timestamptz,
  revoked_at timestamptz,
  last_used_at timestamptz,
  created_at timestamptz not null default now()
);
create index api_keys_project_id_idx on api_keys (project_id);
create index api_keys_created_by_user_id_idx on api_keys (created_by_user_id);
create index api_keys_active_prefix_idx on api_keys (key_prefix) where revoked_at is null;

-- 4. Living PRD / SRS Documents, Immutable Versions & Atomic FR Nodes (FR-DOC-001)
create table spec_documents (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  doc_type text not null check (doc_type in ('PRD', 'SRS', 'OVERVIEW')),
  slug text not null check (slug ~ '^[a-z0-9-]{2,80}$'),
  title text not null check (char_length(title) between 1 and 200),
  current_version integer not null default 1 check (current_version >= 1),
  content_md text not null,
  updated_at timestamptz not null default now(),
  created_at timestamptz not null default now(),
  unique (project_id, slug)
);
create index spec_documents_project_id_idx on spec_documents (project_id);

create table spec_versions (
  id bigint generated always as identity primary key,
  spec_document_id bigint not null references spec_documents(id) on delete cascade,
  version integer not null check (version >= 1),
  content_md text not null,
  change_summary text not null,
  actor_label text not null,
  created_at timestamptz not null default now(),
  unique (spec_document_id, version)
);
create index spec_versions_spec_document_id_idx on spec_versions (spec_document_id);

create table requirement_nodes (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  spec_document_id bigint not null references spec_documents(id) on delete cascade,
  code text not null check (code ~ '^FR-[A-Z0-9]+-[0-9]{3,4}$'),
  title text not null,
  priority text not null check (priority in ('P0', 'P1', 'P2')),
  status text not null default 'ACTIVE' check (status in ('ACTIVE', 'DEPRECATED')),
  invariants_md text not null default '',
  gherkin_ac text not null,
  version integer not null default 1,
  updated_at timestamptz not null default now(),
  unique (project_id, code)
);
create index requirement_nodes_project_id_idx on requirement_nodes (project_id);
create index requirement_nodes_spec_document_id_idx on requirement_nodes (spec_document_id);

-- 5. Architecture Decision Records (ADRs) & Impact Reports (FR-ADR-001)
create table adrs (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  code text not null check (code ~ '^ADR-[0-9]{3,4}$'),
  title text not null check (char_length(title) between 1 and 220),
  status text not null default 'DRAFT'
    check (status in ('DRAFT', 'PROPOSED', 'ACCEPTED', 'SUPERSEDED', 'DEPRECATED', 'REJECTED')),
  version integer not null default 1 check (version >= 1),
  supersedes_adr_id bigint references adrs(id) on delete set null,
  superseded_by_adr_id bigint references adrs(id) on delete set null,
  context_md text not null,
  options_considered jsonb not null default '[]'::jsonb,
  decision_md text not null,
  consequences_md text not null,
  approved_by_user_id bigint references users(id) on delete set null,
  approved_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (project_id, code),
  check (supersedes_adr_id is null or supersedes_adr_id <> id)
);
create index adrs_project_id_idx on adrs (project_id);
create index adrs_supersedes_adr_id_idx on adrs (supersedes_adr_id);
create index adrs_superseded_by_adr_id_idx on adrs (superseded_by_adr_id);
create index adrs_approved_by_user_id_idx on adrs (approved_by_user_id);
create index adrs_project_accepted_idx on adrs (project_id, code) where status = 'ACCEPTED';

create table adr_impact_reports (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  old_adr_id bigint not null references adrs(id) on delete restrict,
  new_adr_id bigint not null references adrs(id) on delete restrict,
  idempotency_key text not null,
  impact_summary jsonb not null,
  created_at timestamptz not null default now(),
  unique (project_id, idempotency_key)
);
create index adr_impact_reports_project_id_idx on adr_impact_reports (project_id);
create index adr_impact_reports_old_adr_id_idx on adr_impact_reports (old_adr_id);
create index adr_impact_reports_new_adr_id_idx on adr_impact_reports (new_adr_id);

-- 6. Mockup & 5-State UI Contracts via FigCraft Local MCP (FR-MOCK-001 — Zero Cloud Object Storage Needed!)
create table mockup_artifacts (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  code text not null check (code ~ '^MOCK-[0-9]{3,4}$'),
  title text not null,
  asset_kind text not null default 'FIGCRAFT_LOCAL'
    check (asset_kind in ('FIGCRAFT_LOCAL', 'FIGCRAFT_SNAPSHOT_DB', 'EXTERNAL_FIGMA')),
  figcraft_path text,
  figcraft_page text,
  figcraft_node_id text,
  figcraft_snapshot jsonb,
  external_url text,
  ui_state_contract jsonb not null default '{}'::jsonb,
  version integer not null default 1,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (project_id, code)
);
create index mockup_artifacts_project_id_idx on mockup_artifacts (project_id);

-- 7. Agile Sprints, Kanban Tasks & Implementation Receipts (FR-KAN-001, FR-MCP-001)
create table sprints (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  name text not null,
  goal text not null default '',
  status text not null default 'PLANNED' check (status in ('PLANNED', 'ACTIVE', 'COMPLETED')),
  starts_at timestamptz,
  ends_at timestamptz,
  created_at timestamptz not null default now()
);
create index sprints_project_id_idx on sprints (project_id);

create table tasks (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  sprint_id bigint references sprints(id) on delete set null,
  code text not null check (code ~ '^TASK-[0-9]{1,6}$'),
  task_type text not null default 'FEATURE'
    check (task_type in ('FEATURE', 'BUG', 'REFACTOR', 'DESIGN', 'CHORE')),
  title text not null check (char_length(title) between 1 and 240),
  description_md text not null default '',
  acceptance_criteria_md text not null default '',
  status text not null default 'BACKLOG'
    check (status in ('BACKLOG', 'READY', 'IN_PROGRESS', 'BLOCKED', 'IN_REVIEW', 'DONE', 'CANCELLED')),
  priority text not null default 'P1' check (priority in ('P0', 'P1', 'P2')),
  drift_status text not null default 'CLEAN'
    check (drift_status in ('CLEAN', 'ADR_OUTDATED', 'SPEC_UPDATED', 'MOCKUP_UPDATED')),
  blocked_reason text,
  position double precision not null default 1000,
  version integer not null default 1 check (version >= 1),
  claimed_by_agent text,
  claimed_api_key_id bigint references api_keys(id) on delete set null,
  lease_expires_at timestamptz,
  source_impact_report_id bigint references adr_impact_reports(id) on delete set null,
  touched_files_hint jsonb not null default '[]'::jsonb,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (project_id, code)
);
create index tasks_project_id_status_pos_idx on tasks (project_id, status, position);
create index tasks_sprint_id_idx on tasks (sprint_id);
create index tasks_claimed_api_key_id_idx on tasks (claimed_api_key_id);
create index tasks_source_impact_report_id_idx on tasks (source_impact_report_id);
create index tasks_active_leases_idx on tasks (project_id, lease_expires_at)
  where status = 'IN_PROGRESS' and lease_expires_at is not null;

create table task_implementation_receipts (
  id bigint generated always as identity primary key,
  task_id bigint not null references tasks(id) on delete cascade,
  api_key_id bigint references api_keys(id) on delete set null,
  agent_label text not null,
  touched_files jsonb not null,
  git_commit_sha text,
  verification_summary text not null,
  untested_surfaces jsonb not null default '[]'::jsonb,
  complied_adr_codes jsonb not null default '[]'::jsonb,
  idempotency_key text not null,
  created_at timestamptz not null default now(),
  unique (task_id, idempotency_key)
);
create index task_receipts_task_id_idx on task_implementation_receipts (task_id);
create index task_receipts_api_key_id_idx on task_implementation_receipts (api_key_id);

-- 8. Directed Traceability Graph Edges (Task <-> FR <-> ADR <-> Mockup <-> File Path)
create table traceability_links (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  source_type text not null check (source_type in ('TASK', 'FR', 'ADR', 'MOCKUP')),
  source_id bigint not null,
  relation_type text not null
    check (relation_type in ('IMPLEMENTS_FR', 'GOVERNED_BY_ADR', 'USES_MOCKUP', 'TOUCHES_FILE', 'SPAWNED_FROM_ADR')),
  target_type text not null check (target_type in ('TASK', 'FR', 'ADR', 'MOCKUP', 'FILE_PATH')),
  target_id bigint,
  target_ref text not null,
  created_at timestamptz not null default now(),
  unique (project_id, source_type, source_id, relation_type, target_type, target_ref)
);
create index traceability_links_project_source_idx on traceability_links (project_id, source_type, source_id);
create index traceability_links_project_target_idx on traceability_links (project_id, target_type, target_ref);

-- 9. Append-Only Idempotency & Agent Audit Log (FR-AUD-001)
create table agent_audit_logs (
  id bigint generated always as identity primary key,
  project_id bigint not null references projects(id) on delete cascade,
  api_key_prefix text,
  actor_user_id bigint references users(id) on delete set null,
  action_or_tool text not null,
  entity_type text not null,
  entity_code text not null,
  before_version integer,
  after_version integer,
  outcome_status text not null,
  redacted_metadata jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now()
);
create index agent_audit_logs_project_created_idx on agent_audit_logs (project_id, created_at desc);
create index agent_audit_logs_actor_user_id_idx on agent_audit_logs (actor_user_id);
```

---

## 5. Architecture Decision Records Awal Proyek (`Bootstrap ADRs`)

### `ADR-001`: Go Modular Monolith + React SPA dari Generator `create-ridhuan-backend`
- **Status:** `Accepted` | **Konteks:** Dibutuhkan backend berjejak memori sangat kecil (`< 50 MB RAM`) agar sanggup berjalan mulus di GCP `e2-micro` Free Tier sekaligus melayani SSE waktu nyata dan endpoint JSON-RPC MCP.
- **Opsi:** (A) NestJS/Node.js (~150–250 MB RAM idle), (B) **Go Modular Monolith + React SPA (`create-ridhuan-backend --template golang --frontend react`) [Dipilih]**, (C) Microservices terpisah untuk Kanban & MCP.
- **Keputusan:** Pilih **Opsi B**. Satu binary Go menangani REST UI, SSE live board, dan `/api/mcp` di atas satu transaksi ACID PostgreSQL.

### `ADR-002`: Pemisahan Aset Biner Mockup & Backup ke Cloudflare R2
- **Status:** `Accepted` | **Konteks:** Disk `e2-micro` terbatas `30 GB` dan egress gratis GCP hanya `1 GB/bulan`, sedangkan gambar mockup `PNG/WEBP/SVG` berukuran jutaan byte.
- **Opsi:** (A) Simpan blob gambar di disk lokal VM / `bytea` Postgres, (B) **Cloudflare R2 Free Tier (`10 GB` storage, `\$0` egress) via Presigned URL [Dipilih]**.
- **Keputusan:** Pilih **Opsi B**. Database PostgreSQL hanya menyimpan teks spesifikasi, graf ketertelusuran, dan key objek R2. Browser dan agen mengambil gambar langsung dari R2 tanpa membebani bandwidth GCP.
