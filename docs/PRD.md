# Product Requirements Document (PRD): SpecPulse (Mini Kanban AI)
**Platform Manajemen Proyek Agile & Living Specification Berbasis MCP untuk Kolaborasi Developer & AI Coding Agent**

- **Versi Dokumen:** `1.0.0`
- **Tanggal:** `2026-12-24` (`Asia/Jakarta`)
- **Tahap SDLC:** `Stage 1 — Product Discovery & Requirements Specification (/shadow-discovery)`
- **Status:** `APPROVED BY MONARCH — Stage 1 Locked`
- **Riset Pengguna Primer:** `NOT TESTED / NO PRIMARY INTERVIEWS` (Seluruh klaim perilaku pengguna di luar brief langsung diberi label epistemik eksplisit sesuai disiplin `ISO/IEC/IEEE 29148:2018`).

---

## Legenda Disiplin Epistemik
Setiap klaim produk, arsitektur, dan aturan bisnis pada PRD ini menggunakan satu penanda sumber kebenaran:
- `[EVIDENCE]` — Fakta yang teramati langsung dari brief Monarch atau standar teknis terverifikasi (MCP Spec, OWASP ASVS 5.0, OWASP Agentic Top 10 2026).
- `[PROPOSAL]` — Rekomendasi desain produk/teknis dari Shadow Army untuk disetujui Monarch.
- `[ASSUMPTION]` — Hipotesis kerja yang belum divalidasi eksperimen nyata; wajib disertai risiko dan rencana validasi pada Bab 10.
- `[NEEDS VALIDATION]` — Keputusan bisnis/kebijakan terbuka yang berdampak pada batas otorisasi, arsitektur deployment, atau mutasi status destruktif.

---

## 1. Ringkasan Eksekutif & 5 Pertanyaan Strategi Fondasional

### 1.1 Latar Belakang Masalah (`Problem Validation`)
Developer yang membangun perangkat lunak bersama AI Coding Agent (seperti Gemini, Claude Code, Cursor, Antigravity) dengan disiplin dokumentasi ketat (`PRD`, `SRS`, `ADR`, `Mockup`) menghadapi masalah **Context Drift & Architectural Ripple Blindness** `[EVIDENCE: User Brief]`:
1. **Dokumen Statis Bercampur Keputusan Usang:** Saat proyek berjalan, *Architecture Decision Record* (`ADR`) sering berubah (mis. `ADR-002: Auth via JWT LocalStorage` digantikan oleh `ADR-007: Auth via HttpOnly Session Cookie`). AI agent yang membaca folder `docs/` secara mentah sering membaca dokumen lama atau gagal memahami bagian kode mana yang sudah terlanjur dibangun berdasarkan `ADR-002` `[EVIDENCE: User Brief]`.
2. **Tidak Ada Propagasi Otomatis dari Perubahan ADR ke Backlog Refactor:** Ketika sebuah ADR berubah, kode yang sudah `DONE` menjadi *architectural debt*. Saat ini developer harus melacak manual fitur/file mana yang terdampak dan membuat tiket refactor satu per satu `[EVIDENCE: User Brief]`.
3. **Keterputusan Rantai Mockup -> Spesifikasi -> Kanban -> Implementasi:** AI agent tidak memiliki satu sumber kebenaran terstruktur (*Single Source of Truth*) yang menyatukan rancangan UI/mockup, kriteria penerimaan (`SRS/FR`), aturan arsitektur aktif (`ADR`), dan status pengerjaan di papan Agile/Scrum Kanban `[EVIDENCE: User Brief]`.

### 1.2 Lima Pertanyaan Strategi (`Five Foundational Strategy Questions`)
| # | Dimensi Strategi | Jawaban & Analisis | Label |
| :--- | :--- | :--- | :--- |
| 1 | **Validasi Masalah** | Perubahan arsitektur (`ADR`) di tengah implementasi selalu memicu *rework* lintas file yang sudah selesai; tanpa pelacakan relasi `ADR <-> Task <-> File`, AI agent menghasilkan kode inkonsisten (setengah pola lama, setengah pola baru). | `[EVIDENCE: User Brief]` |
| 2 | **Target Pengguna** | **Primer:** Solo Builder / Tech Lead (*AI-Augmented Engineer*) yang memimpin 1 atau lebih AI Coding Agent. **Sekunder:** Tim engineering kecil (`2–10` developer) yang berbagi satu papan Scrum & repositori spesifikasi. | `[ASSUMPTION: ASM-01]` |
| 3 | **Kesesuaian Solusi (`Root Cause Fit`)** | Bukan sekadar aplikasi Kanban + Wiki biasa, melainkan **Requirement & Architecture Knowledge Graph** yang diekspos melalui **MCP Server berautentikasi API Key**. AI agent tidak membaca seluruh dokumen mentah, melainkan menerima **Compiled Execution Capsule** yang hanya memuat `ADR` berstatus `ACCEPTED` (menyaring otomatis `SUPERSEDED`), `FR` terkait, dan kontrak `Mockup` terkini. | `[PROPOSAL]` |
| 4 | **Irisan Uji Terkecil (`MVP`)** | Aplikasi web proyek tunggal/workspace dengan: (a) Penyimpanan dokumen terstruktur (`PRD`, `SRS`, `ADR`, `Mockup`), (b) Relasi ketertelusuran (`Traceability Graph`), (c) **ADR Supersession Impact Engine** yang menerbitkan tiket `REFACTOR` ke Backlog, (d) Papan Scrum/Kanban, dan (e) **MCP Server + Scoped API Key** dengan 7 *narrow tools*. | `[PROPOSAL]` |
| 5 | **Lanskap Solusi Saat Ini** | **Jira/Linear + Notion:** Punya MCP, tetapi tidak memahami semantik `ADR Supersession -> Code Refactor Backlog` maupun kompilasi kapsul konteks anti-dokumen-usang. **Markdown di Git (`docs/`):** Dekat dengan kode, tetapi tanpa state machine Kanban, tanpa kunci klaim tugas (*task lease*), dan rawan dibaca campur aduk oleh AI agent. | `[PROPOSAL]` |

### 1.3 Konsep Kunci Produk ("Ide Inti untuk Monarch")
> [!IMPORTANT]
> **Tiga Pilar Pembeda Utama SpecPulse (Mini Kanban AI):**
> 1. **Compiled Context Capsule via MCP:** Saat AI agent mengambil tugas dari Kanban (`claim_and_get_task_capsule`), server mengompilasi paket konteks presisi tinggi berisi: deskripsi Task, Acceptance Criteria Gherkin dari `SRS`, referensi visual/komponen dari `Mockup`, daftar `ADR` yang **sedang aktif saja**, serta daftar file kode terkait—menghemat token dan mencegah halusinasi akibat membaca ADR usang.
> 2. **ADR Ripple & Refactor Backlog Generator:** Setiap tugas yang diselesaikan AI agent wajib menyertakan **Implementation Receipt** (daftar path file yang diubah, commit SHA, dan ID ADR yang dipatuhi). Ketika `ADR-002` diubah statusnya menjadi `SUPERSEDED` oleh `ADR-005`, sistem otomatis menelusuri graf ketergantungan, menandai fitur/file lama sebagai `IMPACTED_BY_ADR`, dan menerbitkan kartu backlog bertipe `REFACTOR` lengkap dengan *diff* keputusan lama vs baru.
> 3. **Scoped API Key & Guardrail MCP Zero-Trust:** Setiap AI agent terhubung lewat MCP menggunakan API Key khusus per proyek (`mk_live_<prefix>_<secret>`) dengan izin terpisah (`read:specs`, `write:tasks`, `propose:specs`, `approve:adr`). Mutasi berisiko tinggi (seperti mengganti ADR aktif atau menghapus task) wajib melewati antrean persetujuan manusia (*Human-in-the-Loop / HITL*) kecuali diberi izin eksplisit.

### 1.4 Metrik Keberhasilan (`Goal - Signal - Metric`)
| Kategori | Goal | Signal | Target Metrik (MVP) | Label |
| :--- | :--- | :--- | :--- | :--- |
| **Akurasi Konteks AI** | Menghilangkan pembacaan ADR usang oleh AI agent | Rasio kapsul tugas MCP yang bebas referensi `SUPERSEDED`/`DEPRECATED` ADR | `100%` kapsul tugas hanya mengekspos ADR `ACCEPTED` (kecuali diff migrasi pada tiket `REFACTOR`) | `[PROPOSAL]` |
| **Kecepatan Tanggap Perubahan ADR** | Otomatisasi penerbitan backlog saat keputusan berubah | Waktu dari `ADR Superseded` hingga daftar tiket `REFACTOR` terbit | `<= 2 detik` untuk proyek dengan `<= 1.000` task & `<= 5.000` link graf | `[PROPOSAL]` |
| **Kepatuhan Update Agent** | AI agent selalu memperbarui Kanban dari mockup hingga selesai | Persentase transisi `DONE` yang memiliki `Implementation Receipt` lengkap | `100%` (ditolak secara deterministik oleh server jika receipt kosong) | `[PROPOSAL]` |
| **Efisiensi Konteks (`Mana Conservation`)** | Menghemat konsumsi token saat AI membaca spesifikasi | Ukuran payload `claim_and_get_task_capsule` dibanding baca seluruh folder `docs/` | Reduksi token input spesifikasi `>= 60%` (`<= 32 KB` per kapsul tugas) | `[ASSUMPTION: ASM-02]` |

---

## 2. Batas Ruang Lingkup (`In-Scope MVP` vs `Out-of-Scope`)

| Area | In-Scope (MVP — Phase 1) `[PROPOSAL]` | Out-of-Scope (Phase 2+ / Non-Goals) `[PROPOSAL]` |
| :--- | :--- | :--- |
| **Manajemen Dokumen** | Editor & repositori terstruktur Markdown + Metadata AST untuk `PRD`, `SRS` (dengan ekstraksi node `FR-*`), dan `ADR` (`ADR-NNN`) lengkap dengan riwayat versi (*immutable revision history*) & *diff viewer*. | Kolaborasi kursor *real-time* ala Google Docs (CRDT/Yjs multi-user serentak dalam milidetik); ekspor `.docx`/`.pdf` terformat korporat. |
| **Rancangan Mockup** | Lampiran aset Mockup (`PNG`, `WEBP`, `SVG`), tautan eksternal (Figma/Excalidraw URL), **UI Component & State Contract** (daftar state `loading/empty/error/success`, token, catatan interaksi), dan penautan `MOCK-NNN` ke `FR-NNN` & kartu Kanban. | Kanvas desain vektor *built-in* pengganti Figma atau konversi otomatis gambar piksel menjadi kode HTML tanpa keterlibatan AI agent eksternal. |
| **Engine ADR & Dampak** | Siklus hidup ADR (`DRAFT -> PROPOSED -> ACCEPTED -> SUPERSEDED | DEPRECATED`), grafik relasi `ADR <-> FR <-> Task <-> File Path`, kalkulasi *Blast Radius*, dan generator otomatis kartu backlog `REFACTOR`. | Eksekusi *auto-refactor* kode langsung di server manajemen proyek (perubahan kode tetap dieksekusi oleh AI agent di IDE/mesin developer). |
| **Agile Scrum & Kanban** | Papan Kanban multi-kolom (`BACKLOG`, `READY`, `IN_PROGRESS`, `IN_REVIEW`, `DONE`, `BLOCKED`), manajemen `Sprint`, batas `WIP`, *Definition of Ready (DoR)*, *lease-based task claiming* untuk AI agent, dan *Implementation Receipt*. | Perhitungan finansial *Earned Value Management (EVM)*, penggajian/penagihan jam kerja klien (*time-billing*), Gantt chart lintas portofolio korporat. |
| **Kontrol MCP & API Key** | Endpoint **Streamable HTTP MCP** (`/api/mcp`) + jembatan lokal opsional, autentikasi `Bearer API Key` per proyek dengan *granular scopes*, batas *rate-limit*, *idempotency key*, dan log audit setiap panggilan tool AI. | Marketplace publik plugin pihak ketiga atau orkestrasi billing token LLM (platform ini tidak memanggil API OpenAI/Gemini sendiri pada MVP — AI agent milik user yang memanggil MCP server ini!). |
| **Integrasi Git** | Pencatatan referensi path file (`src/...`), nama branch, dan commit SHA melalui laporan MCP AI agent (+ opsional webhook GitHub/GitLab sederhana di `P1`). | Hosting Git server internal atau *code review diff viewer* penuh pengganti GitHub/GitLab Pull Request. |

> [!TIP]
> **Keunggulan Arsitektur Tanpa Biaya Token LLM (`Zero-LLM-Bill Architecture`):** Pada MVP, platform ini bertindak murni sebagai **Deterministic State, Graph & MCP Server**. Penalaran dilakukan oleh AI agent milik pengguna (Gemini/Antigravity/Claude/Cursor) yang terhubung via MCP API Key, sehingga biaya operasional server web sangat rendah dan deterministik!

---

## 3. Matriks Pemangku Kepentingan, Aktor & Batas Otorisasi (`RBAC + API Key Scopes`)

| Aktor / Peran | Lingkup Data (`Tenant / Project`) | Hak Akses yang Diizinkan (`Permitted Actions`) | Larangan Eksplisit (`Negative AuthZ`) | Sumber / Status |
| :--- | :--- | :--- | :--- | :--- |
| `Project Owner` (Manusia) | Workspace & seluruh Proyek miliknya | CRUD Proyek, menerbitkan/mencabut API Key MCP, menyetujui (`ACCEPT` / `SUPERSEDE`) ADR, menyetujui/menolak draf backlog `REFACTOR`, mengatur Sprint & papan Kanban. | Tidak pernah melihat *raw secret* API Key setelah penciptaan awal (hanya hash yang disimpan). | `[PROPOSAL]` |
| `Human Collaborator / Tech Lead` (Manusia) | Proyek yang ditugaskan (`project_id`) | Menulis/memperbarui PRD/SRS/Mockup, menyetujui PR/kartu di `IN_REVIEW -> DONE`, mengelola Sprint & backlog. | Tidak dapat menghapus Proyek atau mengelola API Key level Owner kecuali diberi peran `Project Admin`. | `[PROPOSAL]` |
| `AI Agent — Reader` (MCP API Key: `scope = read:*`) | Terkunci ketat ke `project_id` milik API Key (diinjeksi server) | Memanggil `get_project_context`, `read_spec_document`, `get_kanban_board`. | **DILARANG (`403`)** mengubah dokumen, mengklaim task, memindahkan kartu Kanban, atau mengakses `project_id` lain. | `[EVIDENCE: OWASP ASI03]` |
| `AI Agent — Builder` (MCP API Key: `scope = agent:implement`) | Terkunci ketat ke `project_id` milik API Key | Semua hak `Reader` + mengklaim task `READY` (`claim_and_get_task_capsule`), mengunggah progres/catatan implementasi & memindahkan task hingga `IN_REVIEW` (atau `DONE` jika kebijakan proyek mengizinkan auto-close dengan test receipt). | **DILARANG (`403`)** mengubah status ADR menjadi `ACCEPTED` / `SUPERSEDED` secara sepihak, menghapus dokumen spesifikasi, atau memodifikasi API Key. | `[PROPOSAL]` |
| `AI Agent — Spec Architect` (MCP API Key: `scope = agent:architect`) | Terkunci ketat ke `project_id` milik API Key | Semua hak `Builder` + membuat draf revisi PRD/SRS/Mockup, mengajukan ADR baru berstatus `PROPOSED`, dan menjalankan simulasi dampak (`supersede_adr_and_analyze_impact` dalam mode `PROPOSED_HITL`). | **DILARANG (`403`)** memfinalisasi `SUPERSEDED` ADR tanpa konfirmasi manusia (`HITL_APPROVAL_REQUIRED`), kecuali kebijakan proyek disetel eksplisit oleh Owner `[NEEDS VALIDATION]`. | `[PROPOSAL]` |

---

## 4. Arsitektur Sistem & Pemodelan Alur (`C4, Sequence, State Machine & ERD`)

### 4.1 C4 Level 2 — Container Architecture (`Modular Monolith + MCP Gateway`)
Sesuai prinsip *Right-Sized Engineering*, sistem dirancang sebagai **Modular Monolith** dengan satu database transaksional ACID (`PostgreSQL`) sehingga perubahan status ADR, kalkulasi graf dampak, dan penerbitan tiket backlog dapat dieksekusi secara atomik dalam satu transaksi tanpa risiko *split-brain* `[PROPOSAL]`.

```mermaid
flowchart LR
  subgraph Clients["Actors & AI Hosts"]
    Human["Developer / Monarch (Web Browser)"]
    AgentHTTP["AI Coding Agent (Antigravity / Claude / Gemini CLI)"]
  end

  subgraph App["SpecPulse Web & MCP Platform (Modular Monolith)"]
    WebUI["Next.js / React Web UI (Kanban, Spec Editor, ADR Graph, Mockup Viewer)"]
    REST["REST / RPC API Controller (Session Cookie Auth + CSRF)"]
    MCP["Streamable HTTP MCP Gateway (/api/mcp - Bearer API Key Auth)"]

    subgraph CoreModules["Domain Modules (Strict public.ts Facades)"]
      AuthMod["Identity & API Key Module (Argon2id / SHA-256 Prefix, Rate Limiter)"]
      SpecMod["Living Spec & Mockup Module (PRD, SRS, FR Nodes, Versioning)"]
      AdrMod["ADR & Blast-Radius Impact Engine (Graph Traversal & Refactor Spawner)"]
      KanbanMod["Agile Scrum & Kanban Module (Sprints, Leases, DoR/DoD, Receipts)"]
      AuditMod["Immutable Agent Audit & Telemetry Module"]
    end
  end

  subgraph Storage["Persistence Layer"]
    PG[("PostgreSQL 16+ (ACID Relational + Traceability Graph + FTS)")]
    ObjStore[("S3 / R2 Compatible Object Storage (Mockup PNG/SVG/WEBP Assets)")]
  end

  Human -->|"HTTPS"| WebUI
  WebUI -->|"HTTPS JSON + SSE"| REST
  AgentHTTP -->|"MCP JSON-RPC over HTTPS (Bearer mk_live_...)"| MCP

  REST --> AuthMod
  MCP --> AuthMod
  REST --> SpecMod
  REST --> AdrMod
  REST --> KanbanMod
  MCP --> SpecMod
  MCP --> AdrMod
  MCP --> KanbanMod

  AdrMod -->|"Atomic TX: Spawn Refactor Tasks"| KanbanMod
  SpecMod --> AuditMod
  AdrMod --> AuditMod
  KanbanMod --> AuditMod

  AuthMod --> PG
  SpecMod --> PG
  AdrMod --> PG
  KanbanMod --> PG
  AuditMod --> PG
  SpecMod -->|"Presigned URL (MIME/Size Validated)"| ObjStore
```

### 4.2 Alur Kritis: Perubahan ADR (`Supersession`) -> Kalkulasi Dampak -> Penerbitan Backlog Refactor
Diagram berikut memodelkan bagaimana masalah utama Monarch diselesaikan secara deterministik ketika sebuah keputusan arsitektur berubah di tengah jalan:

```mermaid
sequenceDiagram
  autonumber
  participant Agent as AI Agent (MCP)
  participant MCP as MCP Gateway (/api/mcp)
  participant ADR as ADR & Impact Engine
  participant DB as PostgreSQL (ACID)
  participant UI as Monarch (Web UI)

  Agent->>MCP: tools/call "propose_or_update_spec" (ADR-008: Switch JWT -> HttpOnly Cookie, supersedes: ADR-002)
  MCP->>DB: Validate API Key scope + Insert ADR-008 (state = PROPOSED)
  DB-->>MCP: ADR-008 v1 Created
  MCP-->>Agent: Status: HITL_APPROVAL_REQUIRED + Impact Preview (3 DONE tasks, 7 code files linked to ADR-002)

  UI->>ADR: Review ADR-008 & Impact Preview -> Click "Approve & Generate Refactor Backlog"
  ADR->>DB: BEGIN SERIALIZABLE / ROW-LOCKED TX
  ADR->>DB: Update ADR-002 -> SUPERSEDED (superseded_by = ADR-008)
  ADR->>DB: Update ADR-008 -> ACCEPTED
  ADR->>DB: Flag linked tasks (TASK-12, TASK-15, TASK-19) -> drift_status = ADR_OUTDATED
  ADR->>DB: Pause active task TASK-22 (linked to ADR-002) -> BLOCKED_BY_ADR_CHANGE
  ADR->>DB: Insert Refactor Backlog Tasks (TASK-40..42) with touched_files + ADR-002 vs ADR-008 diff
  ADR->>DB: Insert Immutable Audit Log + SSE Event -> COMMIT
  DB-->>UI: 200 OK (3 Refactor Cards Published to Top of Backlog)

  Agent->>MCP: tools/call "claim_and_get_task_capsule" (task_id: "TASK-40")
  MCP->>DB: Acquire 30m Agent Lease + Compile Context Capsule (Excludes ADR-002 as active rule; includes Migration Diff -> ADR-008 + target files)
  MCP-->>Agent: Compiled Execution Capsule (Ready for Surgical Code Refactor)
```

### 4.3 Mesin Status Siklus Hidup (`State Machines`)

#### A. Siklus Hidup ADR (`ADR State Machine`)
```mermaid
stateDiagram-v2
  [*] --> DRAFT
  DRAFT --> PROPOSED: Submit for Review (Human / AI Architect)
  PROPOSED --> DRAFT: Request Changes
  PROPOSED --> REJECTED: Reject Decision (Terminal)
  PROPOSED --> ACCEPTED: Approve (Human Project Owner / Tech Lead)
  ACCEPTED --> SUPERSEDED: Superseded by Newer ACCEPTED ADR (Triggers Refactor Engine)
  ACCEPTED --> DEPRECATED: Retire Without Replacement (Triggers Cleanup Check)
  REJECTED --> [*]
  SUPERSEDED --> [*]
  DEPRECATED --> [*]
```

| Dari Status | Ke Status | Aktor Pemicu | Guard / Invariant Wajib | Efek Samping Sistem |
| :--- | :--- | :--- | :--- | :--- |
| `DRAFT` | `PROPOSED` | Human / AI (`agent:architect`) | Konteks, >= 2 opsi alternatif, keputusan, dan konsekuensi tidak boleh kosong. | Jika menargetkan `supersedes_adr_id`, jalankan *dry-run blast radius preview*. |
| `PROPOSED` | `ACCEPTED` | Human (`Owner` / `Tech Lead`) | `If-Match` versi cocok; tidak ada konflik nomor ADR aktif. | ADR masuk daftar aktif di seluruh *Compiled Context Capsule* proyek. |
| `ACCEPTED` | `SUPERSEDED` | Human (`Owner` / `Tech Lead`) | Wajib menunjuk `superseded_by_adr_id` yang berstatus `ACCEPTED` dalam transaksi yang sama. | **Otomatis memicu `ADR Impact Engine`**: menerbitkan tiket `REFACTOR` untuk task `DONE`/`IN_REVIEW` terdampak, dan menahan task `IN_PROGRESS` terdampak menjadi `BLOCKED`. |
| `SUPERSEDED` | `ACCEPTED` | *DILARANG (`409`)* | Status `SUPERSEDED` bersifat terminal (*immutable history*); untuk kembali ke pola lama, buat `ADR- baru` yang men-supersede ADR terakhir. | Menjaga keutuhan jejak sejarah arsitektur. |

#### B. Siklus Hidup Kartu Kanban (`Task Lifecycle State Machine`)
```mermaid
stateDiagram-v2
  [*] --> BACKLOG
  BACKLOG --> READY: DoR Met (Linked FR/ADR + AC Valid)
  READY --> IN_PROGRESS: Claimed by Human or AI Agent (Lease Issued)
  IN_PROGRESS --> READY: Release Lease / Unclaim
  IN_PROGRESS --> BLOCKED: Dependency Missing or Active ADR Superseded
  BLOCKED --> READY: Blocker Resolved / Re-scoped to New ADR
  IN_PROGRESS --> IN_REVIEW: Submit Implementation Receipt (Files + Commit/Test Proof)
  IN_REVIEW --> IN_PROGRESS: Reviewer Requests Fixes
  IN_REVIEW --> DONE: Verified Against AC & Active ADRs
  BACKLOG --> CANCELLED: Scope Dropped
  READY --> CANCELLED: Scope Dropped
```

### 4.4 Pemodelan Data Konseptual (`Entity-Relationship Diagram`)
```mermaid
erDiagram
  WORKSPACES ||--o{ PROJECTS : contains
  PROJECTS ||--o{ API_KEYS : authorizes_mcp
  PROJECTS ||--o{ SPEC_DOCUMENTS : stores
  SPEC_DOCUMENTS ||--|{ SPEC_VERSIONS : versions
  SPEC_DOCUMENTS ||--o{ REQUIREMENT_NODES : extracts_fr
  PROJECTS ||--o{ ADRS : governs
  ADRS ||--o| ADRS : supersedes
  PROJECTS ||--o{ MOCKUP_ARTIFACTS : designs
  PROJECTS ||--o{ SPRINTS : schedules
  PROJECTS ||--o{ TASKS : tracks
  SPRINTS ||--o{ TASKS : groups
  TASKS ||--o{ TASK_IMPLEMENTATION_RECEIPTS : proves
  PROJECTS ||--o{ TRACEABILITY_LINKS : connects
  ADRS ||--o{ ADR_IMPACT_REPORTS : triggers
  PROJECTS ||--o{ AGENT_AUDIT_LOGS : records

  API_KEYS {
    uuid id PK
    uuid project_id FK
    string key_prefix UK
    string secret_hash
    jsonb scopes
    timestamptz expires_at
    timestamptz revoked_at
    timestamptz last_used_at
  }

  ADRS {
    uuid id PK
    uuid project_id FK
    string code
    string title
    string status
    int version
    uuid supersedes_adr_id FK
    uuid superseded_by_adr_id FK
    text context_md
    jsonb options_considered
    text decision_md
    text consequences_md
  }

  MOCKUP_ARTIFACTS {
    uuid id PK
    uuid project_id FK
    string code
    string title
    string asset_type
    string storage_key_or_url
    jsonb ui_state_contract
    int version
  }

  TASKS {
    uuid id PK
    uuid project_id FK
    uuid sprint_id FK
    string code
    string task_type
    string status
    string priority
    string drift_status
    int version
    string claimed_by_agent
    timestamptz lease_expires_at
    uuid source_impact_report_id FK
  }

  TRACEABILITY_LINKS {
    uuid id PK
    uuid project_id FK
    string source_type
    uuid source_id
    string relation_type
    string target_type
    string target_ref
  }
```

---

## 5. Spesifikasi Kontrak MCP Server & Scoped API Key (`AI Agent Control Plane`)

Mengikuti prinsip keamanan **Zero-Trust Tool Boundaries** (`OWASP Top 10 for Agentic Applications 2026: ASI01–ASI10`), MCP server TIDAK menumpahkan 50 endpoint REST mentah ke LLM, melainkan mengekspos **7 Tool Semantik Sempit (`Narrow Intent Tools`)** `[PROPOSAL]`:

### 5.1 Aturan Keamanan Protokol MCP (Non-Negotiables)
1. **Injeksi `project_id` di Sisi Server (`Zero Tenant Spoofing`):** Parameter `project_id` atau `workspace_id` **dihilangkan sepenuhnya** dari JSON Schema argumen tool MCP! Server mengekstrak `project_id` secara eksklusif dari token `Authorization: Bearer mk_live_<prefix>_<secret>` yang telah diverifikasi hash-nya `[EVIDENCE: OWASP ASI03]`.
2. **Pembungkusan Output sebagai Data Tidak Dipercaya:** Setiap konten dokumen atau komentar yang dikembalikan ke AI agent dibungkus metadata terstruktur dan batas ukuran payload (`<= 32 KB` per panggilan, dengan *cursor pagination* / *section selector*) agar tidak meledakkan *context window* agent.
3. **Kunci Optimistik (`expected_version`) & `idempotency_key`:** Setiap tool mutasi wajib menyertakan `idempotency_key` (mencegah duplikasi tiket saat koneksi retry) dan `expected_version` pada pembaruan entitas (mengembalikan `409 VERSION_CONFLICT` jika manusia dan AI mengedit kartu yang sama secara bersamaan).

### 5.2 Katalog 7 Tool MCP Inti
| # | Nama Tool MCP | Sifat & Scope Minimum | Fungsi Utama & Output Terstruktur |
| :--- | :--- | :--- | :--- |
| 1 | `get_project_context` | `readOnlyHint: true` (`read:specs`) | Mengambil ringkasan proyek, Sprint aktif, daftar indeks dokumen (`PRD`, `SRS`, `Mockup`), daftar **hanya `ACCEPTED` ADRs** (judul + ringkasan aturan 2 kalimat), serta ringkasan jumlah kartu Kanban per kolom + kartu yang `BLOCKED` / `ADR_OUTDATED`. |
| 2 | `read_spec_document` | `readOnlyHint: true` (`read:specs`) | Membaca dokumen spesifik (`PRD`, `SRS`, `ADR-NNN`, `MOCK-NNN`, atau node `FR-MOD-NNN`) beserta daftar tautan ketertelusuran (`traceability_links`) dan URL aset mockup. Mendukung filter `section_heading` agar hemat token. |
| 3 | `propose_or_update_spec` | Mutating (`agent:architect`) | Membuat atau memperbarui revisi dokumen `PRD`/`SRS`, kontrak `Mockup`, atau mengajukan `ADR` baru (`DRAFT`/`PROPOSED`). Mencatat `change_summary` dan menaikkan `version` secara atomik. |
| 4 | `supersede_adr_and_analyze_impact` | Mutating + `HITL` (`agent:architect`) | Menghitung *blast radius* jika `old_adr_code` digantikan oleh `new_adr_code` (daftar `FR`, `Task` berstatus `DONE`/`IN_PROGRESS`, dan path file kode yang tertaut). Mengembalikan laporan dampak terstruktur dan menyiapkan antrean persetujuan `HITL_APPROVAL_REQUIRED` (atau mengeksekusi langsung jika API key memiliki scope `approve:adr` yang diaktifkan Owner). |
| 5 | `get_kanban_board` | `readOnlyHint: true` (`read:tasks`) | Menampilkan kartu pada Sprint aktif atau Backlog dengan filter `status`, `task_type` (`FEATURE`, `BUG`, `REFACTOR`, `DESIGN`), `priority`, dan kesiapan `DoR`. |
| 6 | `claim_and_get_task_capsule` | Mutating (`agent:implement`) | Mengunci kartu `READY` untuk sesi AI agent (`lease_ttl_minutes = 30`, otomatis lepas jika agent mati/timeout), memindahkan status ke `IN_PROGRESS`, dan mengembalikan **Compiled Execution Capsule** (detail Task + Gherkin AC dari `FR-*` + detail `MOCK-*` + seluruh aturan lengkap `ADR-*` yang tertaut & aktif + daftar file kode historis jika bertipe `REFACTOR`). |
| 7 | `update_task_progress` | Mutating (`agent:implement`) | Memperbarui checklist sub-tugas, menambah log progres/kendala (`BLOCKED`), memperbarui tautan mockup, atau mengajukan penyelesaian ke `IN_REVIEW`/`DONE` dengan melampirkan **Implementation Receipt** wajib (`touched_files[]`, `git_commit_sha`, `verification_summary`, `untested_surfaces[]`, `complied_adr_codes[]`). |

---

## 6. Kebutuhan Fungsional (`Functional Requirements`) & Kriteria Penerimaan 4-Jalur (`Gherkin`)

### `FR-AUTH-001` — Manajemen API Key MCP Terikat Proyek & Pencabutan Instan (`Priority: P0`)
- **Aktor:** `Project Owner`, `MCP Gateway`
- **Aturan Bisnis / Invariant:**
  1. Format kunci: `mk_live_<8_char_public_prefix>_<32_char_csprng_secret>`.
  2. Server hanya menampilkan *raw key* tepat **satu kali** saat pembuatan; database hanya menyimpan `key_prefix` (unik) dan `secret_hash` (`SHA-256` dengan *server pepper* atau `Argon2id`) beserta daftar `scopes[]` dan `expires_at`.
  3. Kunci yang telah `revoked_at IS NOT NULL` atau melewati `expires_at` wajib ditolak seketika (`0ms` cache stale window untuk pencabutan).

```gherkin
Feature: FR-AUTH-001 Project-Scoped MCP API Key Lifecycle & Zero-Trust Enforcement

  Background:
    Given project "PRJ-01" owned by "u-monarch" exists
    And project "PRJ-02" owned by "u-other" exists

  @AC-AUTH-001-01 @happy-path
  Scenario: Project Owner creates a scoped API key and AI Agent authenticates via MCP
    When "u-monarch" sends POST /api/v1/projects/PRJ-01/api-keys with scopes ["read:specs", "read:tasks", "agent:implement"]
    Then the HTTP status is 201
    And the response returns plaintext key matching "^mk_live_[a-zA-Z0-9]{8}_[a-zA-Z0-9]{32}$" once
    And database stores secret_hash without plaintext secret
    When an MCP client calls POST /api/mcp tool "get_project_context" with header "Authorization: Bearer <generated_key>"
    Then the HTTP status is 200 and returned context belongs strictly to "PRJ-01"

  @AC-AUTH-001-02 @negative-validation
  Scenario: Reject API key creation with unknown scope or past expiration date
    When "u-monarch" sends POST /api/v1/projects/PRJ-01/api-keys with scopes ["root:sudo"] or expires_at in the past
    Then the HTTP status is 422
    And error code is "INVALID_API_KEY_CONFIGURATION"
    And zero API key records are persisted

  @AC-AUTH-001-03 @role-tenant-boundary
  Scenario: Read-only API key cannot mutate Kanban and cannot cross project boundary
    Given an API key "mk_live_ro123456_..." exists for "PRJ-01" with scope ["read:specs"]
    When an MCP client calls tool "update_task_progress" for a task in "PRJ-01" or passes spoofed metadata for "PRJ-02"
    Then the MCP Gateway rejects execution with HTTP 403 / JSON-RPC error "FORBIDDEN_SCOPE"
    And zero task records in "PRJ-01" or "PRJ-02" are modified

  @AC-AUTH-001-04 @idempotency-concurrency
  Scenario: Revoked API key fails closed immediately during concurrent agent tool calls
    Given active API key "key-01" for "PRJ-01"
    When "u-monarch" sends POST /api/v1/projects/PRJ-01/api-keys/key-01/revoke with "Idempotency-Key: rev-01"
    And "u-monarch" retries the same revoke request with "Idempotency-Key: rev-01"
    Then both revoke requests return HTTP 200 with identical revoked_at timestamp
    And any subsequent MCP call using "key-01" returns HTTP 401 "API_KEY_REVOKED" immediately
```

---

### `FR-DOC-001` — Repositori Living PRD/SRS Terversi & Penautan Graf Ketertelusuran (`Priority: P0`)
- **Aktor:** `Project Owner`, `Tech Lead`, `AI Agent — Spec Architect`
- **Aturan Bisnis / Invariant:**
  1. Setiap dokumen (`PRD`, `SRS`, `ARCHITECTURE_OVERVIEW`) menyimpan revisi berurutan (`version = 1, 2, ...`) yang *append-only* pada tabel `spec_versions`.
  2. Setiap kebutuhan fungsional dalam SRS diberi ID permanen (`FR-MOD-NNN`) yang tidak pernah didaur ulang meskipun berstatus `DEPRECATED`.
  3. Perubahan pada `FR-MOD-NNN` yang sudah memiliki kartu Kanban `DONE` otomatis memberi penanda `SPEC_UPDATED_REVIEW_NEEDED` pada kartu atau tampilan ketertelusuran.

```gherkin
Feature: FR-DOC-001 Versioned PRD/SRS Document Store & Atomic FR Node Extraction

  Background:
    Given project "PRJ-01" has SRS document "DOC-SRS-01" at version 2 containing requirement "FR-PAY-001"

  @AC-DOC-001-01 @happy-path
  Scenario: Update SRS document with optimistic lock and preserve immutable version history
    When an authorized user or "agent:architect" calls propose_or_update_spec for "DOC-SRS-01" with expected_version 2 and "Idempotency-Key: doc-upd-3"
    Then document "DOC-SRS-01" advances to version 3
    And version 2 remains intact and queryable in spec_versions with diff summary

  @AC-DOC-001-02 @negative-validation
  Scenario: Reject duplicate FR identifier or empty requirement acceptance criteria
    When a user submits an SRS update defining duplicate ID "FR-PAY-001" twice in different modules or with empty content
    Then the server returns HTTP 422 "INVALID_SPEC_STRUCTURE"
    And "DOC-SRS-01" remains at version 2

  @AC-DOC-001-03 @role-tenant-boundary
  Scenario: Builder-scoped AI agent cannot overwrite approved SRS specifications
    Given an MCP client authenticated with scope ["agent:implement"] (without "agent:architect")
    When the client calls tool "propose_or_update_spec" on "DOC-SRS-01"
    Then the server returns 403 "FORBIDDEN_SCOPE"
    And "DOC-SRS-01" remains at version 2

  @AC-DOC-001-04 @idempotency-concurrency
  Scenario: Concurrent edit with stale expected_version fails closed without overwriting human edits
    Given "DOC-SRS-01" was just updated by a human in Web UI to version 3
    When an AI agent submits propose_or_update_spec with stale expected_version 2
    Then the server returns 409 "VERSION_CONFLICT" including latest server version 3
    And human edits in version 3 are preserved intact
```

---

### `FR-ADR-001` — Siklus Hidup ADR, Supersession & Generator Otomatis Backlog Refactor (`Priority: P0`)
- **Aktor:** `Project Owner`, `Tech Lead`, `AI Agent — Spec Architect`
- **Aturan Bisnis / Invariant:**
  1. Setiap ADR memiliki kode permanen (`ADR-001`, `ADR-002`, ...) dan wajib mendokumentasikan `Context`, `Options Considered (>= 2)`, `Decision`, serta `Consequences`.
  2. Ketika `ADR-OLD` (`ACCEPTED`) digantikan oleh `ADR-NEW` (`ACCEPTED`), sistem dalam **satu transaksi ACID**:
     - Mengubah `ADR-OLD.status = SUPERSEDED` dan `ADR-OLD.superseded_by_adr_id = ADR-NEW.id`.
     - Menelusuri semua `TASKS` yang tertaut ke `ADR-OLD` (baik langsung maupun lewat `FR` atau `TASK_IMPLEMENTATION_RECEIPTS.complied_adr_codes`):
       - Jika Task berstatus `DONE` atau `IN_REVIEW`: set `drift_status = ADR_OUTDATED` dan **langsung menerbitkan kartu baru bertipe `REFACTOR` secara otomatis ke kolom `BACKLOG` aktif** `[EVIDENCE: Monarch Sign-Off Q-02]` yang mewarisi daftar `touched_files[]` dari receipt lama serta menautkan `ADR-OLD -> ADR-NEW`.
       - Jika Task berstatus `IN_PROGRESS`: transisikan ke `BLOCKED` dengan alasan `BLOCKED_BY_ADR_SUPERSESSION` agar AI agent yang sedang bekerja berhenti dan tidak menulis kode dengan pola usang!
       - Jika Task berstatus `BACKLOG` atau `READY`: perbarui tautan ketergantungan dari `ADR-OLD` ke `ADR-NEW` dan beri bendera `RECHECK_DOR`.

```gherkin
Feature: FR-ADR-001 ADR Supersession Blast-Radius Calculation & Automated Refactor Backlog

  Background:
    Given project "PRJ-01" has "ADR-002" (JWT in localStorage) in state "ACCEPTED"
    And task "TASK-10" is in state "DONE" with receipt touched_files ["src/auth/client.ts", "src/api/http.ts"] linked to "ADR-002"
    And task "TASK-14" is in state "IN_PROGRESS" linked to "ADR-002"
    And draft "ADR-005" (HttpOnly SameSite=Lax Session Cookie) is in state "PROPOSED" targeting supersedes="ADR-002"

  @AC-ADR-001-01 @happy-path
  Scenario: Approving superseding ADR atomically spawns Refactor Backlog tasks and blocks outdated WIP
    When Project Owner "u-monarch" approves "ADR-005" superseding "ADR-002" with "Idempotency-Key: sup-002-005"
    Then the HTTP status is 200
    And "ADR-002" transitions to "SUPERSEDED" with superseded_by="ADR-005"
    And "ADR-005" transitions to "ACCEPTED"
    And "TASK-10" is flagged with drift_status="ADR_OUTDATED"
    And a new task of type "REFACTOR" is created in "BACKLOG" referencing ["src/auth/client.ts", "src/api/http.ts"], supersedes_from="ADR-002", and active_adr="ADR-005"
    And "TASK-14" transitions from "IN_PROGRESS" to "BLOCKED" with reason "BLOCKED_BY_ADR_SUPERSESSION"

  @AC-ADR-001-02 @negative-validation
  Scenario: Reject ADR proposal lacking alternatives or attempting circular supersession
    When an actor submits an ADR to state "PROPOSED" with fewer than 2 options_considered or superseding itself
    Then the HTTP status is 422 "INVALID_ADR_CONTRACT"
    And no ADR state transition occurs

  @AC-ADR-001-03 @role-tenant-boundary
  Scenario: AI Agent cannot unilaterally finalize ADR supersession without Human-in-the-Loop approval
    Given an MCP client with scope ["agent:architect"] (without explicit auto-approve Owner override)
    When the client calls "supersede_adr_and_analyze_impact" for "ADR-002" -> "ADR-005"
    Then the tool returns status "HITL_APPROVAL_REQUIRED" with blast_radius preview (impactedDoneTasks: 1, impactedWipTasks: 1, impactedFiles: 2)
    And "ADR-002" remains "ACCEPTED" until approved by "u-monarch"

  @AC-ADR-001-04 @idempotency-concurrency
  Scenario: Retrying ADR supersession approval never creates duplicate Refactor tasks
    When "u-monarch" replays the approval request with "Idempotency-Key: sup-002-005" or tries to supersede an already "SUPERSEDED" ADR with a different key
    Then the replay with same key returns HTTP 200 with the exact existing impact report and 1 Refactor task
    And a competing request with a different key against already-superseded "ADR-002" returns HTTP 409 "ADR_ALREADY_SUPERSEDED"
```

---

### `FR-MOCK-001` — Manajemen Rancangan Mockup & Kontrak State UI (`Priority: P0`)
- **Aktor:** `Project Owner`, `Tech Lead`, `AI Agent — Spec Architect`, `AI Agent — Builder`
- **Aturan Bisnis / Invariant:**
  1. Setiap entitas `MOCK-NNN` dapat menyimpan aset gambar (`PNG`, `WEBP`, `SVG` maks `10 MB`, divalidasi *magic bytes*, SVG disanitasi dari `<script>`/event handler untuk mencegah Stored XSS) dan/atau URL desain eksternal (Figma/Excalidraw), ditambah **Structured UI State Contract** (`default`, `loading`, `empty`, `error`, `disabled`, komponen/token kunci).
  2. Ketika `MOCK-NNN` ditautkan ke kartu Kanban `TASK-NNN`, panggilan MCP `claim_and_get_task_capsule` menyertakan URL aset sementara (*signed URL*) atau path referensi beserta JSON `ui_state_contract` sehingga AI agent multimodal ( seperti Gemini) dapat menginspeksi mockup visual sekaligus mematuhi semua state UI.

```gherkin
Feature: FR-MOCK-001 Mockup & UI State Contract Linking from Design to Implementation

  Background:
    Given project "PRJ-01" has requirement "FR-KAN-001" and task "TASK-21" (Build Kanban Card Drawer)

  @AC-MOCK-001-01 @happy-path
  Scenario: Attach validated mockup image and UI state contract to task and serve in MCP capsule
    When "u-monarch" uploads "drawer-v1.png" (2 MB valid PNG) with ui_state_contract covering ["default", "loading", "empty", "error"] and links "MOCK-004" to "TASK-21"
    Then "MOCK-004" is persisted at version 1 and linked to "TASK-21"
    When an AI agent claims "TASK-21" via MCP "claim_and_get_task_capsule"
    Then the returned capsule includes "MOCK-004" signed image URL and complete ui_state_contract JSON

  @AC-MOCK-001-02 @negative-validation
  Scenario: Reject disguised executable upload or unsanitized XSS SVG payload
    When an actor uploads a file named "mockup.png" whose magic bytes are ELF/EXE or exceeds 10 MB
    Then the server rejects upload with HTTP 422 "UNSUPPORTED_OR_UNSAFE_MEDIA"
    And zero objects are committed to storage

  @AC-MOCK-001-03 @role-tenant-boundary
  Scenario: Signed mockup asset URL and metadata are isolated per project
    When a user or API key belonging to "PRJ-02" requests metadata for "MOCK-004" of "PRJ-01"
    Then the server returns HTTP 404 without leaking existence or filenames

  @AC-MOCK-001-04 @idempotency-concurrency
  Scenario: Updating mockup to v2 flags in-progress UI task with visual revision notice
    Given "TASK-21" is "IN_PROGRESS" referencing "MOCK-004" v1
    When "u-monarch" updates "MOCK-004" to v2 with expected_version 1
    Then "MOCK-004" advances to v2 and "TASK-21" receives an activity alert "MOCKUP_UPDATED_TO_V2"
```

---

### `FR-KAN-001` & `FR-MCP-001` — Papan Scrum/Kanban, Lease Klaim AI Agent, Kapsul Konteks & Implementation Receipt (`Priority: P0`)
- **Aktor:** `Project Owner`, `Tech Lead`, `AI Agent — Builder`
- **Aturan Bisnis / Invariant:**
  1. **Definition of Ready (`DoR`) Gate:** Kartu bertipe `FEATURE` atau `REFACTOR` hanya dapat masuk ke `READY` jika memiliki minimal 1 kriteria penerimaan yang dapat diuji dan tidak tertaut ke ADR yang berstatus `SUPERSEDED` (kecuali sebagai sumber `supersedes_from` pada tiket `REFACTOR`).
  2. **Lease-Based Task Claiming (Anti-Zombie Agent Lock):** Saat AI agent memanggil `claim_and_get_task_capsule`, kartu dikunci untuk sesi agent tersebut selama `30 menit` (`lease_expires_at = DB now() + 30m`). Jika agent crash dan tidak memperbarui *heartbeat*/progres hingga lease habis, kartu dapat diklaim ulang tanpa intervensi manual database.
  3. **Filtered Active-Only ADR Compilation:** Kapsul konteks **dilarang keras** menyertakan ADR berstatus `SUPERSEDED`, `DEPRECATED`, atau `REJECTED` di dalam bagian `active_architectural_constraints[]`.
  4. **Mandatory Implementation Receipt (`DoD` Gate):** Transisi dari `IN_PROGRESS` ke `IN_REVIEW` atau `DONE` lewat MCP wajib menyertakan `touched_files[]` (non-empty untuk task kode), `verification_summary`, dan `complied_adr_codes[]`. Server otomatis membuat baris `TRACEABILITY_LINKS` antara `Task <-> File Path <-> ADR` dari receipt ini!

```gherkin
Feature: FR-KAN-001 & FR-MCP-001 Lease-Based Task Claiming, Clean Context Capsule & Receipt Enforcement

  Background:
    Given project "PRJ-01" has "ADR-001" (PostgreSQL, ACCEPTED), "ADR-002" (JWT, SUPERSEDED), and "ADR-005" (HttpOnly Cookie, ACCEPTED)
    And task "TASK-30" is in state "READY" linked to "FR-AUTH-001", "ADR-001", and "ADR-005" at version 1

  @AC-MCP-001-01 @happy-path
  Scenario: AI Agent claims READY task, receives capsule free of superseded ADRs, and submits valid receipt
    When AI Agent "gemini-session-A" calls "claim_and_get_task_capsule" for "TASK-30" with "Idempotency-Key: claim-30-a"
    Then "TASK-30" transitions to "IN_PROGRESS" at version 2 with lease_expires_at 30 minutes ahead
    And capsule.active_architectural_constraints contains "ADR-001" and "ADR-005"
    And capsule.active_architectural_constraints does NOT contain "ADR-002"
    When "gemini-session-A" calls "update_task_progress" moving "TASK-30" to "IN_REVIEW" with expected_version 2, touched_files ["src/auth/session.ts"], verification_summary "Vitest 8/8 PASS", and complied_adr_codes ["ADR-005"]
    Then "TASK-30" transitions to "IN_REVIEW" at version 3
    And traceability links from "ADR-005" and "TASK-30" to "src/auth/session.ts" are persisted

  @AC-MCP-001-02 @negative-validation
  Scenario: Reject transition to IN_REVIEW or DONE when Implementation Receipt is missing or cites superseded ADR
    Given "TASK-30" is "IN_PROGRESS" at version 2
    When "gemini-session-A" calls "update_task_progress" to "IN_REVIEW" with empty touched_files or citing superseded "ADR-002" in complied_adr_codes
    Then the server rejects the transition with 422 "INVALID_IMPLEMENTATION_RECEIPT"
    And "TASK-30" remains "IN_PROGRESS" at version 2

  @AC-MCP-001-03 @role-tenant-boundary
  Scenario: Second AI Agent cannot hijack an active non-expired task lease
    Given "TASK-30" is "IN_PROGRESS" with active lease owned by "gemini-session-A" expiring in 25 minutes
    When another AI Agent "agent-session-B" calls "claim_and_get_task_capsule" for "TASK-30" without force_takeover human approval
    Then the server returns 409 "TASK_LEASE_ACTIVE" indicating current holder and lease_expires_at

  @AC-MCP-001-04 @idempotency-concurrency
  Scenario: Updating a task whose linked ADR was superseded mid-flight fails closed with drift warning
    Given "TASK-30" is "IN_PROGRESS" linked to "ADR-005"
    And "u-monarch" just superseded "ADR-005" with "ADR-009", transitioning "TASK-30" to "BLOCKED"
    When "gemini-session-A" attempts to move "TASK-30" to "IN_REVIEW" using old expected_version
    Then the server returns 409 "BLOCKED_BY_ADR_SUPERSESSION" instructing the agent to re-fetch context for "ADR-009"
```

---

### Kebutuhan Fungsional Pendukung (`P1 / P2 — Ringkasan Terstruktur`)
| ID | Judul Kebutuhan | Prioritas | Invariant & Perilaku Utama |
| :--- | :--- | :---: | :--- |
| `FR-AUD-001` | **Log Audit Imutabel Aktivitas AI Agent & Manusia** | `P1` | Setiap panggilan tool MCP mutasi mencatat `timestamp`, `api_key_prefix`, `agent_label`, `tool_name`, `entity_id`, `before_version`, `after_version`, dan `status` secara *append-only* (tanpa mengekspos secret). Mendukung fitur *One-Click Revert* ke `spec_versions` sebelumnya dari Web UI. |
| `FR-GIT-001` | **Sinkronisasi Referensi File & Commit Git** | `P1` | Memvalidasi normalisasi path file relatif (`src/...`, menolak path absolut atau traversal `../`) pada *Implementation Receipt*, serta menyediakan tampilan **File-to-ADR Impact Map** (melihat file `src/auth/session.ts` diatur oleh ADR mana saja). |
| `FR-EXP-001` | **Sinkronisasi Dua Arah `docs/` Repo Lokal via MCP / CLI** | `P2` | Menyediakan perintah ekspor snapshot `PRD.md`, `SRS.md`, dan `docs/adr/ADR-*.md` yang bersih sebagai artefak bacaan di repositori Git tanpa kehilangan sumber kebenaran di database proyek. |

---

## 7. Kamus Data Inti & Spesifikasi Kontrak Endpoint / Error

### 7.1 Kamus Data Entitas Kunci (`Data Dictionary`)
| Entitas.Field | Tipe Data | Wajib? | Default | Validasi / Enum | Deskripsi |
| :--- | :--- | :---: | :--- | :--- | :--- |
| `api_keys.key_prefix` | `VARCHAR(16)` | Ya | — | `^mk_live_[a-zA-Z0-9]{8}$`, `UNIQUE` | Identifikasi publik API Key untuk lookup O(1) & tampilan audit UI. |
| `api_keys.scopes` | `JSONB` (`string[]`) | Ya | `["read:specs","read:tasks"]` | Subset dari `read:specs`, `read:tasks`, `agent:implement`, `agent:architect`, `approve:adr` | Izin granular MCP per kunci. |
| `adrs.status` | `VARCHAR(20)` | Ya | `'DRAFT'` | `DRAFT \| PROPOSED \| ACCEPTED \| SUPERSEDED \| DEPRECATED \| REJECTED` | Status siklus hidup ADR. |
| `tasks.task_type` | `VARCHAR(20)` | Ya | `'FEATURE'` | `FEATURE \| BUG \| REFACTOR \| DESIGN \| CHORE` | Klasifikasi kartu Kanban; `REFACTOR` otomatis dibuat oleh ADR Impact Engine. |
| `tasks.status` | `VARCHAR(20)` | Ya | `'BACKLOG'` | `BACKLOG \| READY \| IN_PROGRESS \| BLOCKED \| IN_REVIEW \| DONE \| CANCELLED` | Kolom workflow Scrum/Kanban. |
| `tasks.drift_status` | `VARCHAR(24)` | Ya | `'CLEAN'` | `CLEAN \| ADR_OUTDATED \| SPEC_UPDATED \| MOCKUP_UPDATED` | Indikator sinkronisasi terhadap perubahan dokumen hulu. |
| `traceability_links.relation_type` | `VARCHAR(32)` | Ya | — | `IMPLEMENTS_FR \| GOVERNED_BY_ADR \| USES_MOCKUP \| TOUCHES_FILE \| SPAWNED_FROM_IMPACT` | Sisi berarah (*directed edge*) pada graf ketertelusuran proyek. |

### 7.2 Kontrak Endpoint Utama (`Web API & MCP Gateway`)
| Method & Path | Autentikasi | Request / Payload Utama | Respons Sukses | Kode Error (`RFC 9457 Problem Details`) |
| :--- | :--- | :--- | :--- | :--- |
| `POST /api/mcp` | `Bearer mk_live_...` | JSON-RPC 2.0 (`tools/list`, `tools/call`) + `Origin` check | `200 OK` (`application/json` atau `text/event-stream`) | `401` (Invalid/Revoked Key), `403` (Forbidden Scope), `429` (Rate Limit) |
| `POST /api/v1/projects/{id}/api-keys` | Session Cookie (`Owner`) | `{ name, scopes[], expiresAt }` | `201 Created` (`{ id, keyPrefix, plaintextKeyOnce }`) | `401`, `403`, `422` (Invalid Scope/Expiry) |
| `POST /api/v1/projects/{id}/adrs/{adrId}/supersede` | Session Cookie (`Owner`/`Lead`) + `Idempotency-Key` | `{ newAdrId, publishMode: "BACKLOG" \| "DRAFT_QUEUE", expectedVersion }` | `200 OK` (`{ impactReportId, spawnedTaskIds[], blockedTaskIds[] }`) | `403`, `404`, `409` (`ADR_ALREADY_SUPERSEDED` / `VERSION_CONFLICT`), `422` |
| `GET /api/v1/projects/{id}/events` | Session Cookie | SSE stream untuk live update papan Kanban saat AI agent memindahkan kartu | `200 OK` (`text/event-stream`, `X-Accel-Buffering: no`) | `401`, `403` |

---

## 8. Kebutuhan Non-Fungsional Terkuantifikasi (`NFR`) & Model Konsistensi

### 8.1 Kontrak NFR Terkuantifikasi (`Metric + Baseline + Verification Gate`)
| ID | Atribut Kualitas | Target Kuantitatif & Baseline Beban Operasi | Standar Acuan | Metode Verifikasi & Gate |
| :--- | :--- | :--- | :--- | :--- |
| `NFR-01` | **Latensi MCP & Web API** | MCP Read (`get_project_context`, `claim_and_get_task_capsule`) `p95 <= 200ms`; MCP Write & ADR Blast-Radius Traversal `p95 <= 450ms` pada `50 RPS` (`1.000` task & `10.000` edge graf per proyek) `[ASSUMPTION: ASM-03]` | ISO/IEC 25010 Performance Efficiency | Benchmark staging k6 terikat persetujuan (`/shadow-perf`) |
| `NFR-02` | **Efisiensi Payload Konteks AI** | Respons `claim_and_get_task_capsule` dibatasi keras `<= 32 KB` UTF-8 JSON (dengan pemotongan cerdas & pointer `read_spec_document` bila lampiran sangat panjang); `0` byte kebocoran ADR berstatus `SUPERSEDED` pada daftar aturan aktif | MCP Spec & Token Governance | Unit + Contract test deterministik (`/shadow-test`) |
| `NFR-03` | **Keamanan Aplikasi, API Key & MCP** | OWASP ASVS 5.0 Level 2 & OWASP Agentic Top 10 (`ASI01–ASI10`): hash API key non-reversibel, pencabutan key efektif `< 1s`, sanitasi SVG/Markdown anti-XSS, validasi `Origin` anti-DNS-rebinding, rate limit `120 req/menit` per API key | OWASP ASVS 5.0 & OWASP GenAI 2026 | Uji keamanan statis & probe otorisasi negatif (`/shadow-sec`) |
| `NFR-04` | **Ketersediaan & Pemulihan Data** | Ketersediaan bulanan `99.5%` (MVP SaaS/VPS); PostgreSQL PITR / backup teruji dengan `RPO <= 15 menit` dan `RTO <= 60 menit` `[PROPOSAL]` | ISO/IEC 25010 Reliability | Uji *ephemeral backup restore drill* (`/shadow-resilience`) |
| `NFR-05` | **Aksesibilitas & Kerajinan UI Web** | WCAG 2.2 Level AA (`>= 4.5:1` teks, `>= 3:1` kontrol UI & `:focus-visible` ring, target sentuh mobile `>= 44x44px`, navigasi keyboard penuh pada papan Kanban selain drag-and-drop), responsif `320px–1920px` tanpa *horizontal overflow* | W3C WCAG 2.2 AA | Audit Playwright + axe-core (`/shadow-browser`, `/shadow-accessibility`) |
| `NFR-06` | **Jejak Audit & Retensi** | `100%` mutasi dokumen, status ADR, penerbitan/pencabutan API key, dan panggilan mutasi MCP tercatat *append-only* dengan redaksi secret otomatis, disimpan minimal `1 tahun` (atau seumur proyek pada mode *self-hosted*) | ISO/IEC 27001:2022 A.8.15 | Uji integrasi database & constraint check (`/shadow-db`, `/shadow-test`) |
| `NFR-07` | **Live UI Sync Latency** | Ketika AI agent memindahkan kartu Kanban lewat MCP, Web UI milik Monarch yang sedang terbuka memperbarui posisi kartu via SSE dalam `p95 <= 1.5 detik` tanpa *manual page refresh* | Modern Web UX | Uji integrasi SSE end-to-end (`/shadow-realtime`, `/shadow-browser`) |

### 8.2 Model Konsistensi & Penanganan Kegagalan (`Consistency & Failure Assumptions`)
- **Strict ACID (PostgreSQL Transaction):** Transisi status ADR (`ACCEPTED -> SUPERSEDED`) beserta pembuatan kartu `REFACTOR` dan pemblokiran task `IN_PROGRESS`, klaim lease kartu Kanban (`SELECT ... FOR UPDATE`), kenaikan nomor versi dokumen (`spec_versions`), dan pencabutan API Key. Jika DB utama gagal mengunci baris, permintaan ditolak bersih (`409`/`503`) tanpa state setengah jadi.
- **Eventual Consistency (`< 1.5s`):** Pengiriman notifikasi SSE ke browser Web UI yang sedang membuka papan Kanban, serta pembaruan indeks pencarian teks penuh (*Full-Text Search* jika dipisah ke worker). Jika koneksi SSE putus, klien melakukan *reconnect* dengan `Last-Event-ID` atau *re-fetch* snapshot papan.
- **Clock Skew Safety:** Perhitungan kedaluwarsa `api_keys.expires_at` dan `tasks.lease_expires_at` wajib menggunakan waktu server database tunggal (`PostgreSQL now()`), tidak pernah mempercayai jam lokal dari mesin AI agent.

---

## 9. Matriks Risiko Asumsi 5-Dimensi & Analisis Pre-Mortem

### 9.1 Matriks Risiko Asumsi (`5-Dimension Assumption Register`)
| ASM-ID | Dimensi | Hipotesis (`[ASSUMPTION]`) | Dampak Jika Salah | Bukti Saat Ini | Eksperimen Validasi Termurah | Gate Validasi |
| :--- | :--- | :--- | :---: | :---: | :--- | :--- |
| `ASM-01` | **VALUE** | Developer bersedia menautkan `ADR` dan `FR` ke kartu Kanban (atau membiarkan AI agent `agent:architect` menautkannya otomatis) demi mendapatkan *automated refactor backlog* saat ADR berubah. | `CRITICAL` | `WEAK` (Brief Monarch) | Buat alur *Auto-Link Suggestion* oleh AI saat memecah PRD/SRS menjadi kartu Kanban sehingga beban klik manual manusia `< 30 detik` per fitur. | Sebelum Sprint 2 |
| `ASM-02` | **FEASIBILITY** | *Implementation Receipt* yang dilaporkan AI agent (`touched_files[]` & `complied_adr_codes[]`) cukup akurat untuk memetakan dampak file saat ADR berubah tanpa harus mem-parsing AST seluruh repo Git di server web. | `HIGH` | `MODERATE` | Validasi lewat skema wajib pada `update_task_progress` + opsi verifikasi `git diff --name-only` di instruksi sistem MCP (`MCP Prompt / Skill`). | Prototype MVP |
| `ASM-03` | **USABILITY** | Peringatan perubahan ADR yang langsung memblokir task `IN_PROGRESS` membantu mencegah *wasted coding*, bukan membuat developer frustrasi karena terlalu sering terblokir pada editan redaksional kecil. | `HIGH` | `NONE` | Bedakan tegas antara **Minor Editorial Edit** pada ADR (`typo/clarification` — tidak memicu *supersession*) vs **Semantic Supersession** (`ADR-OLD -> ADR-NEW` — memicu *refactor engine*). | Desain UX (`/shadow-design`) |
| `ASM-04` | **VIABILITY** | Arsitektur *Zero-LLM-Bill* (server hanya melayani MCP + Graph deterministik; LLM berjalan di host AI agent user) memadai untuk semua fitur MVP tanpa perlu langganan API LLM di backend web. | `MEDIUM` | `STRONG` | Uji seluruh 7 alur tool MCP langsung dari Antigravity / Gemini CLI pada tahap prototype lokal. | Prototype MVP |
| `ASM-05` | **ETHICS & PRIVACY** | Dokumen PRD/SRS/ADR pengguna dapat memuat rahasia dagang & detail arsitektur keamanan internal; kebocoran lintas-proyek pada endpoint MCP akan berakibat fatal. | `CRITICAL` | `STRONG` | Terapkan isolasi proyek berbasis kunci server-side (tanpa parameter `project_id` di argumen LLM) + uji penetrasi otorisasi silang otomatis di CI. | Sebelum Rilis MVP |

### 9.2 Analisis Pre-Mortem (`Tigers | Paper Tigers | Elephants`)
- **Tiger 1 (Ancaman Nyata Berdampak Tinggi — *Backlog Spamming*):** Jika satu ADR fondasional (mis. penggantian ORM database) memiliki 40 task `DONE`, menerbitkan 40 kartu `REFACTOR` terpisah sekaligus akan membanjiri papan Kanban!
  - *Mitigasi di MVP:* **Grouped Refactor Epic / Module Bundling** — ADR Impact Engine mengelompokkan file/task terdampak berdasarkan modul/direktori tingkat atas (mis. `src/modules/auth`, `src/modules/billing`) dan menampilkannya terlebih dahulu di layar **Impact Preview & Triage** sebelum diterbitkan ke `BACKLOG`.
- **Tiger 2 (Ancaman Nyata — *Prompt Injection di Dalam Konten Tiket/Dokumen*):** Jika kolaborator eksternal menyisipkan instruksi jahat di komentar tiket, AI agent yang membacanya lewat MCP bisa terpicu memanggil tool mutasi berbahaya.
  - *Mitigasi di MVP:* Pemisahan scope API key (`agent:implement` tidak bisa mengubah ADR/menghapus proyek), penandaan data tak dipercaya pada payload MCP, dan wajib `HITL_APPROVAL_REQUIRED` untuk aksi berdampak struktural.
- **Paper Tiger (Kekhawatiran Semu):** *"Apakah kita butuh Graph Database khusus seperti Neo4j sejak hari pertama?"* — **Tidak.** Skala graf proyek perangkat lunak (`< 50.000` node/edge per proyek) ditangani dengan sangat cepat (`< 15ms` dengan indeks komposit + Recursive CTE maks kedalaman 3) di PostgreSQL biasa tanpa beban operasional dua database.
- **Elephant (Kebenaran Sistemik yang Sering Diabaikan):** AI agent terkadang lupa memanggil `update_task_progress` setelah selesai menulis kode jika tidak dipandu. Solusinya: MCP server harus menyertakan **MCP Prompt Template / `instructions`** bawaan yang menginstruksikan host AI agent untuk selalu mengikuti siklus `claim_and_get_task_capsule -> code & test -> update_task_progress(receipt)`.

---

## 10. Keputusan Kunci yang Telah Disahkan Monarch (`[EVIDENCE: Monarch Sign-Off]`)

Seluruh keputusan terbuka pada Stage 1 telah disahkan oleh Monarch:

| ID | Keputusan Kebijakan | Ketetapan Final Monarch (`[EVIDENCE]`) |
| :--- | :--- | :--- |
| `Q-01` | **Model Deployment & Multi-Tenancy MVP** | **Self-Hosted / Personal Cloud dulu** (fondasi skema tetap memiliki `workspace_id` + `project_id` siap multi-project; fokus kecepatan fitur MCP, ADR Engine & Kanban; arsitektur dioptimalkan untuk Google Cloud Free Tier + opsi Cloudflare R2 / Supabase). |
| `Q-02` | **Kebijakan Penerbitan Kartu Refactor Saat ADR Berubah** | **Langsung terbit otomatis ke kolom `BACKLOG` aktif** begitu ADR baru disetujui (`ACCEPTED` menggantikan ADR lama), tanpa tertahan di antrean draf terpisah. |

---

## 11. Matriks Ketertelusuran Kebutuhan (`Requirement Traceability Matrix — RTM`)

| Business Goal | Requirement ID | Modul Pemilik | Kontrak API / MCP Tool | Kategori Uji Wajib (`4-Path`) |
| :--- | :--- | :--- | :--- | :--- |
| Kendali aman AI via API Key | `FR-AUTH-001`, `NFR-03` | `Identity & API Key` | `POST /projects/{id}/api-keys`, `POST /api/mcp` | Happy, Invalid Scope (`422`), Cross-Project (`403`), Instant Revoke (`401`) |
| Penyimpanan PRD/SRS terstruktur | `FR-DOC-001`, `NFR-06` | `Living Spec` | `read_spec_document`, `propose_or_update_spec` | Happy, Duplicate FR (`422`), Scope Guard (`403`), Optimistic Lock (`409`) |
| Perubahan ADR -> Backlog Refactor | `FR-ADR-001`, `NFR-01` | `ADR & Impact Engine` | `supersede_adr_and_analyze_impact`, `POST .../supersede` | Happy (Spawn + Block WIP), `<2` Options (`422`), HITL Gate, Idempotent Replay |
| Kesinambungan Mockup -> Kode | `FR-MOCK-001`, `NFR-05` | `Living Spec & Mockup` | `claim_and_get_task_capsule`, Upload Presigned API | Happy, Magic-Byte/XSS Reject (`422`), Tenant Isolation (`404`), Revision Alert |
| Eksekusi Agile Scrum/Kanban terarah | `FR-KAN-001`, `FR-MCP-001`, `NFR-02`, `NFR-07` | `Kanban & MCP Gateway` | `get_kanban_board`, `claim_and_get_task_capsule`, `update_task_progress` | Happy (Zero Superseded ADR), Missing Receipt (`422`), Lease Lock (`409`), Mid-flight ADR Block (`409`) |

---

## 12. Checklist Pintu Keluar Tahap 1 (`Stage 1 Exit Gate Checklist`)
- [x] Batas `In-Scope (MVP)` vs `Out-of-Scope (Phase 2+)` terdokumentasi eksplisit (Bab 2).
- [x] Seluruh klaim produk & teknis diberi penanda epistemik (`[EVIDENCE]`, `[PROPOSAL]`, `[ASSUMPTION]`, `[NEEDS VALIDATION]`) tanpa riset pengguna fiktif.
- [x] Risiko asumsi tinggi (*Value, Usability, Viability, Feasibility, Ethics*) dipetakan beserta eksperimen validasi termurah & Pre-Mortem (Bab 9).
- [x] Seluruh kebutuhan `P0` memiliki kriteria penerimaan deterministik **4-Path Gherkin** (Bab 6).
- [x] Pemeriksaan kontradiksi *Red-Team PRD* lulus (tidak ada konflik antara larangan AI menyetujui ADR sepihak pada Matriks Aktor Bab 3 dengan kriteria penerimaan `AC-ADR-001-03` pada Bab 6).
- [x] Seluruh NFR (`Latensi`, `Ukuran Kapsul Token`, `Keamanan ASVS L2 / Agentic Top 10`, `RPO/RTO`, `WCAG 2.2 AA`, `Audit`, `SSE Sync`) terkuantifikasi lengkap dengan metode verifikasi (Bab 8).
- [x] Keputusan Monarch atas `Q-01` (Self-Hosted / Personal Cloud MVP) dan `Q-02` (Auto-publish tiket `REFACTOR` langsung ke `BACKLOG` aktif) telah dikunci (`Stage 1 PASSED`).
