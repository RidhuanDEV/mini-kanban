# UX Flow, Design System & FigCraft Wireframe Specification — Mini Kanban (SpecPulse)

- **Status:** `STAGE 2A COMPLETED (/shadow-design + figcraft MCP + antislop during)`
- **Lokasi File Desain FigCraft:**
  1. Board Alur UX End-to-End: `./designs/01-UX-Flow-Mini-Kanban.figcraft`
  2. Wireframe & Sistem Komponen: `./designs/02-Wireframes-Mini-Kanban.figcraft`
- **Catatan Sumber Inspirasi (`antislop-ui`):** Penelusuran galeri web eksternal dilewati (fokus pada sistem aplikasi internal *engineering workbench*); arah visual diturunkan langsung dari domain kerja *architectural drafting sheet* sesuai `visual-direction-and-taste.md`.
- **Validasi Usability:** `NOT TESTED / NO PRIMARY INTERVIEWS` (Evaluasi berupa *expert heuristic + mechanical FigCraft audit*).

---

## 1. Design Read & 5-Line Visual Direction

> **Design Read:** Reading this as: AI-native engineering specification & Kanban workbench for technical solo builders and leads, in a warm architectural drafting-sheet functional language, dial `ENERGY 2 / RHYTHM 2 / MOTION 1`.

1. **Subject & Moment:** Developer yang bekerja bersama AI coding agent membuka papan di tengah sprint dan harus tahu dalam `< 2 detik`: *tiket mana yang sedang dikunci (lease) AI agent, apakah perubahan ADR baru saja menerbitkan tiket `REFACTOR` di `BACKLOG`, dan tiket mana yang tertahan (`BLOCKED`)*.
2. **Material from the Subject:** Kertas kerja arsitektur hangat (`#F6F5F0`), lembaran kartu putih bersih (`#FFFFFF`), garis pemisah tipis (`#DCD9CF`), kode spesifikasi monospace (`FR-AUTH-001 · ADR-008`), penghitung waktu *lease* (`sisa 24m 10d`), dan bukti implementasi (`3 file · Go test 14/14 PASS`).
3. **One Memorable Element (Identity Motif):** **Traceability & Lease Strip** pada setiap kartu Kanban dan panel detail—menampilkan rantai `FR-* · ADR-*` dengan font monospace sejajar kiri sehingga silsilah arsitektur terlihat langsung tanpa harus membuka modal.
4. **Palette with Jobs (2–3 Core Neutrals + 1 Deliberate Brand Accent + Semantic States):**
   - Ground Canvas: `--bg-canvas: #F6F5F0` | Primary Sheet: `--bg-surface: #FFFFFF` | Track/Muted: `--bg-muted: #EEECE5` | Hairline: `--border-subtle: #DCD9CF`
   - Primary Ink: `--text-primary: #141413` (`>14:1` pada putih) | Secondary Ink: `--text-secondary: #52514C` (`>6.5:1`) | Muted Label: `--text-muted: #71706A` (`4.6:1` AA)
   - Deliberate Brand Accent: `--brand-primary: #0F5C4C` (Deep Signal Pine, `7.8:1` dengan teks `#FFFFFF`; permukaan aksen lembut `--brand-soft: #E6F2EF`)
   - Semantic States (selalu dipasangkan teks/prefiks eksplisit, tidak pernah warna saja):
     - ADR Impact / Refactor / Warning: `--status-warn-fg: #9A4D08`, `--status-warn-bg: #FEF3C7`, `--status-warn-border: #D97706`
     - Blocked / Superseded / Revoked: `--status-danger-fg: #991B1B`, `--status-danger-bg: #FEE2E2`, `--status-danger-border: #991B1B`
5. **Typography with Jobs:**
   - UI & Dokumen: `Inter` (`20px/28px Semi Bold` judul layar, `16px/22px Semi Bold` judul panel, `14px/20px Regular & Semi Bold` isi utama, `12px/16px` keterangan).
   - Kode Tiket, ADR, Path File & API Key: `JetBrains Mono` / `Consolas` (`12px–14px`, `font-variant-numeric: tabular-nums`).

---

## 2. Inventaris Halaman, Komponen & Frame ID di FigCraft (`02-Wireframes-Mini-Kanban.figcraft`)

| Halaman FigCraft | Frame / Komponen Utama | ID Node | Ukuran | Skor Audit & Catatan |
| :--- | :--- | :---: | :---: | :--- |
| `00 Komponen & Token Desain` | `Button / Primary`, `Button / Secondary`, `Nav / Sidebar Row`, `Card / Kanban Task` | `5`, `7`, `9`, `12` | `44px` min height | Komponen master dengan *bound text properties* (`Label`, `MenuLabel`, `Count`, `TaskCode`, `Priority`, `Title`, `SpecChain`, `MetaLine`). |
| `01 Papan Kanban & Kapsul MCP` | `Desktop — 01 Papan Kanban & Kapsul Konteks MCP` | `19` | `1440 x 960` | Skor `98/100` (`0 high, 0 medium`). Menampilkan Shell Sidebar, Banner Dampak ADR-008, 3 Kolom Kanban, Lease Aktif, dan Inspector Kapsul MCP. |
| `01 Papan Kanban & Kapsul MCP` | `Mobile — 01 Papan Kanban & Bottom Tab Shell` | `161` | `390 x 844` | Collapse responsif: `Sidebar -> Segmented Column Switcher (44px) + Bottom Tab Bar (64px)`. |
| `01 Papan Kanban & Kapsul MCP` | `States — 01 Empty, Loading & 409 ADR Conflict` | `200` | `480 x 844` | First-run Empty State + CTA, Skeleton Loading State sesuai geometri kartu, dan Error `HTTP 409 Conflict` yang menjaga draf input. |
| `02 Living Spec & ADR Impact Engine` | `Desktop — 02 Living Spec & ADR Impact Engine` | `219` | `1440 x 960` | Skor `99/100` (`0 high, 0 medium`). Three-pane workbench: Sidebar + Indeks PRD/SRS/ADR + Editor ADR-008 dengan tabel **Pratinjau Blast Radius Otomatis** & persetujuan HITL. |
| `03 Mockup Contract & MCP API Keys` | `Desktop — 03 Mockup Contract & MCP API Keys` | `286` | `1440 x 960` | Skor `99/100` (`0 high, 0 medium`). Banner *One-Time API Key Reveal*, daftar key aktif vs `REVOKED`, JSON snippet MCP host, log audit mutasi agent, dan kontrak 5-State `MOCK-002 v2`. |
| `04 Living ERD & API Contracts` | `Desktop — 04 Living ERD Visualizer & API Contracts` | `352` | `1440 x 960` | Skor `95/100` (`0 high, 0 medium`). Kanvas SVG ERD interaktif (`app_users`, `mk_sprints`, `mk_tasks` RLS ON + `1:N`), zoom `75%/100%/125%`, salin Mermaid, inspektor entitas (`SPEC_UPDATED` drift alert), dan tabel Living API Contracts (`MOCK-* <-> API-* <-> ERD-*`). |
| `04 Living ERD & API Contracts` | `States — 04 ERD Empty & Breaking Drift` | `450` | `480 x 640` | First-run Empty State (`upsert_erd_entity` CTA) dan alert Breaking Schema Drift (`SPEC_UPDATED` pada tiket `DONE` tertaut). |
| `05 Agile Scrum, RTM & Metrics` | `Desktop — 05 Agile Scrum, RTM & Metrics` | `462` | `1440 x 960` | Skor `97/100` (`0 high, 0 medium`). 4 kartu metrik (`Sprint Aktif`, `Cycle Time`, `Rasio REFACTOR`, `Cakupan RTM`), grafik Burndown & Velocity, Epics & Sprints (maks 1 `ACTIVE` + Retro), dan tabel RTM nyata. |
| `06 Kanban 6-Kolom, DAG-DoD & Tim` | `Desktop — 06 Papan Kanban 6-Kolom, DAG & DoD` | `567` | `1440 x 960` | Skor `96/100` (`0 high, 0 medium`). Filter Sprint & Assignee, 6 kolom (`BACKLOG`, `READY`, `IN_PROGRESS`, `BLOCKED`, `IN_REVIEW`, `DONE`) + `Arsip CANCELLED`, badge Story Points/Epic/Dependensi/DoD, badge `Live SSE`, dan Kapsul MCP v2 (`ERD-*`, `API-*`, guard DAG `409`). |
| `06 Kanban 6-Kolom, DAG-DoD & Tim` | `Desktop — 06B Tim RBAC & PROGRESS.md` | `653` | `1440 x 680` | Skor `100/100` (`0 high, 0 medium`). Daftar anggota 4 peran (`OWNER`, `ADMIN`, `MEMBER`, `VIEWER`) dengan proteksi last-owner dan pratinjau snapshot `docs/PROGRESS.md` bebas rahasia. |
| `06 Kanban 6-Kolom, DAG-DoD & Tim` | `Desktop — 06C Pengaturan Proyek & Isolasi Scope` | `685` | `1440 x 720` | Skor `99/100` (`0 high, 0 medium`). Panel pengaturan per proyek (`wipLimit`, `leaseTtlMinutes`, `figcraftDir`, `requireFigcraftOnUi`, `repoUrl`, `defaultBranch`, `defaultDodTemplate`, `customLabels`) + ringkasan binding `mini-kanban-<slug>` & `AGENTS.md`/`CLAUDE.md` pada 1 shared hub. |

> **Catatan Alur UX v2 (`01-UX-Flow-Mini-Kanban.figcraft`):** Halaman `02 Flow v2 — Agile Scrum, ERD, API & SSE` (`page id: 75`) telah ditambahkan secara non-destruktif (halaman `Page 1` lama tetap dipertahankan) untuk memetakan alur 15 MCP tools termasuk Living ERD, API Contracts, sinkronisasi FigCraft, Sprint/DAG/DoD guard, dan Live SSE.

---

## 3. Ketertelusuran `User Story -> Flow -> Screen -> 9-State Machine`

| Requirement | Flow ID | Screen / Frame FigCraft | Cakupan 9-State UI (`shadow-design` §4) |
| :--- | :--- | :--- | :--- |
| `FR-KAN-001`, `FR-MCP-001` | `FLOW-01` (Klaim Lease & Receipt MCP) | Page `01` (`#19`, `#161`, `#200`) | `1. Initial` (READY DoR lulus), `2. Loading` (Skeleton kartu `#206`), `3. Empty` (First-run SRS split CTA `#202`, filter-reset, 403/error terpisah), `4. Partial` (SSE putus -> banner rekoneksi tanpa mematikan bacaan lokal), `5. Populated` (Lease timer `tabular-nums`), `6. Validation` (Receipt kosong ditolak inline `422`), `7. 403` (Key `read:*` ditolak mutasi), `8. Offline` (Tombol mutasi disable + simpan draf), `9. 409 Conflict` (Kartu `#211` saat ADR berubah di tengah pengerjaan). |
| `FR-DOC-001`, `FR-ADR-001` | `FLOW-02` (Supersede ADR -> Auto-Publish Refactor) | Page `02` (`#219`) | Menampilkan hitungan dampak deterministik sebelum klik `Setujui ADR-008 & Terbitkan 2 Tiket Refactor ke Backlog`, serta mencegah klik ganda lewat `Idempotency-Key` & tombol `disabled` saat transaksi berjalan. |
| `FR-AUTH-001`, `FR-MOCK-001` | `FLOW-03` (Scoped API Key & Kontrak Mockup) | Page `03` (`#286`) | Menampilkan *plaintext secret* tepat satu kali dengan tombol salin konfigurasi MCP, status `REVOKED` merah tegas (`0ms` cache window), dan pratinjau aset R2 + matriks 5 state UI. |

---

## 4. Laporan Anti-Slop Delivery Gate (`antislop` Blocks 1–4 — Wireframe Deliverable)

- **Block 1 (Hard Gate):**
  - `R-02` `PASS`: Seluruh mikro-kopi pada antarmuka UI menggunakan tanda titik tengah (`·`) atau titik dua, bebas ketergantungan em-dash dekoratif.
  - `R-03` `PASS`: Semua tombol aksi, baris navigasi, segmen tab mobile, dan tab bawah memiliki tinggi `44px–48px` (`>= 44x44px`); layout mobile `390px` satu kolom tanpa *horizontal overflow*.
  - `R-17 / R-18 / R-36 / R-38` `PASS`: Nol statistik fiktif ("10K+ Users"), nol testimoni palsu, nol klaim palsu, dan placeholder form jujur (`nama@perusahaan.id`, bukan `John Doe`).
  - `R-23 / R-24 / R-26` `PASS`: Setiap item navigasi memetakan langsung ke modul PRD (`Papan Kanban`, `Living PRD & SRS`, `Keputusan ADR`, `Mockup & Kontrak UI`, `MCP & API Keys`, `Log Audit`); setiap tombol memiliki aksi nyata dalam spesifikasi endpoint.
  - `R-25` `PASS`: Kontras warna terverifikasi WCAG 2.2 AA (`#141413` di `#FFFFFF` > `14:1`, `#71706A` di `#FFFFFF` `4.6:1`, `#FFFFFF` di `#0F5C4C` `7.8:1`, `#9A4D08` di `#FEF3C7` `5.4:1`).
  - `R-27` `PASS`: State `Empty`, `Loading Skeleton`, dan `Error 409 Conflict` digambar eksplisit pada frame `#200` dengan alasan dan CTA pemulihan.
  - `R-32 / R-34 / R-35 / R-39 / R-40` `NOT_RUN (Design Phase)`: Perilaku keyboard `Tab/Escape` DOM nyata, `:focus-visible` ring 3:1, `cursor: pointer`, dan klik browser akan diverifikasi saat implementasi React (`/shadow-frontend` -> `/shadow-accessibility` -> `/shadow-browser`).
- **Block 2 (Purpose-Gate):**
  - `R-01 / R-10 / R-12 / R-13` `PASS`: Nol gradien ungu-biru AI, nol glassmorphism, nol glow dekoratif, nol bayangan mengambang massal; pemisahan permukaan menggunakan *hairline stroke* `1px #DCD9CF` dan kontras bidang `#F6F5F0` vs `#FFFFFF`.
  - `R-06 / R-07 / R-08 / R-09 / R-14 / R-19 / R-22` `PASS`: Monospace `Consolas` digunakan khusus untuk ID tiket, kode ADR, path file, dan secret API key; nol badge pemasaran ("AI Powered"); nol grid dekoratif latar belakang; `MOTION 1` hanya transisi state fungsional.
- **Block 3 (Liveliness):**
  - `PASS`: Design Read dideklarasikan sebelum pembuatan layer; dial `ENERGY 2 / RHYTHM 2 / MOTION 1` konsisten; setiap layar punya 1 *focal point* jelas (Papan + Banner Dampak di P1, Tabel Blast Radius di P2, One-Time Key + Config MCP di P3); 1 aksen sengaja (`#0F5C4C`); motif identitas **Traceability & Lease Strip** konsisten di semua kartu.
- **Block 4 (Craftsmanship & Quality Locks):**
  - `C-1..C-5` & `R-05 / R-11 / R-15 / R-16 / R-20 / R-21 / R-29 / R-30 / R-31` `PASS`: CTA spesifik menggunakan kata kerja hasil (`Setujui ADR-008 & Terbitkan 2 Tiket Refactor ke Backlog`, `Buat Scoped API Key`, `Pecah Tiket dari SRS`); hirarki radius terukur (`4, 6, 8, 12px`); nol buzzword AI; bukan klon papan generik karena fokus pada *ADR Blast Radius & Compiled MCP Capsule*.
