# Mini Kanban · Usulan perbaikan papan dan manajemen proyek

**29 Desember 2026 · Bahan keputusan produk dan backlog · Belum diimplementasikan**

Tujuan pertama adalah memindahkan satu kartu ke posisi yang tepat dengan mouse, sentuhan, atau keyboard. Setelah halaman dimuat ulang, pengguna lain melihat urutan yang sama. Jika perpindahan ditolak, pengguna tahu penyebabnya dan bisa memperbaikinya tanpa kehilangan isian.

**Keputusan yang disarankan** — benahi bukti penyelesaian dan aturan perpindahan bersamaan dengan drag-and-drop. Tunda kolom bebas sampai UI, API, dan MCP sepakat tentang arti setiap status. Pertahankan enam kolom yang ada serta arsip terpisah.

[Temuan](#1-temuan-di-repo) · [Prinsip](#2-cara-kerja-kanban) · [Interaksi](#3-desain-papan-interaktif) · [Status](#4-aturan-perpindahan) · [Kontrak](#5-kontrak-aplikasi) · [Backlog](#6-backlog-usulan) · [Kasus batas](#7-skenario-penerimaan-dan-kasus-batas) · [Peluncuran](#8-peluncuran-dan-pengukuran)

### Ringkasan untuk perencanaan

| Urutan | Hasil | Cakupan | Estimasi awal |
|---|---|---|---:|
| P0 | Kartu bisa dipindahkan dan diurutkan dengan aman, termasuk ketika dua pengguna bekerja bersamaan. | MK-01–07 | 44 SP |
| P1 | Pengelolaan relasi desain, persetujuan, kapasitas, kolaborasi dan laporan dapat ditelusuri dari kartu. | MK-08–15 | 55 SP |
| P2 | Papan dapat disesuaikan untuk lebih banyak tim dan volume kerja yang lebih besar. | MK-16–20 | 37 SP |

**Demo pertama yang perlu diminta**. Di dua sesi, pindahkan kartu C sebelum A. Muat ulang keduanya. Urutan C–A–B harus bertahan. Ulangi lewat menu tanpa drag. Terakhir, coba pindahkan ke kolom penuh. Kedua sesi harus tetap sepakat dan kartu tidak boleh memperoleh bukti verifikasi baru.

## 1. Temuan di repo

Dasar pemeriksaan adalah working tree pada HEAD `241ea44b7f315e538964cf8aa9dcfa3546026ede`. Ada perubahan lokal di `mcp.go` dan `service_test.go` saat dibaca. Nomor baris di bawah adalah petunjuk pada saat review. Perilaku instalasi yang berjalan belum diuji. P0 berarti penghambat rilis papan interaktif, P1 berarti prioritas sesudah alur dasar stabil, P2 berarti perlu bukti kebutuhan lebih dulu.

| ID | Bukti dan batas kesimpulan | Dampak | Tiket |
|---|---|---|---|
| G01 | Pengguna melaporkan kartu tidak bisa diseret. [PRD NFR-05](PRD.md#L590) menyebut drag-and-drop dan keyboard. [Panel React](../frontend/src/features/projects/kanban-board-panel.tsx#L758) menyediakan tombol status, tanpa handler drag/drop yang ditemukan di fitur projects. | Pengguna tidak dapat menunjuk posisi baru secara langsung. | MK-04, MK-05 |
| G02 | [Query task](../backend/internal/kanban/postgres_repo.go#L394) memakai waktu pembuatan menaik. [Board](../frontend/src/features/projects/kanban-board-panel.tsx#L1367) memfilter kartu per status. [Input transisi](../backend/internal/kanban/types.go#L351) tidak memuat posisi. | Perubahan urutan hanya di React akan hilang saat data dimuat ulang. | MK-03 |
| G03 | [Fungsi moveTo](../frontend/src/features/projects/kanban-board-panel.tsx#L888) mengisi `docs/verified-by-owner.md` dan `Verified in Mini Kanban UI` saat bukti kosong. | Perpindahan biasa dapat menghasilkan kesan bahwa reviewer telah memverifikasi artefak. | MK-01 |
| G04 | [Mesin status PRD](PRD.md#L196) mencakup Block, Unblock dan revisi. [Tombol kartu](../frontend/src/features/projects/kanban-board-panel.tsx#L776) hanya menawarkan jalur maju tertentu, pembatalan dan pemulihan. [Claim PostgreSQL](../backend/internal/kanban/postgres_repo.go#L740) mengecek beberapa larangan tetapi tidak mensyaratkan READY secara eksplisit di fungsi tersebut. | Tindakan manusia dan agen bisa berbeda. Uji semua pintu masuk sebelum menyimpulkan perilaku runtime. | MK-02, MK-07 |
| G05 | [Penghitung UI](../frontend/src/features/projects/kanban-board-panel.tsx#L1217) hanya menghitung IN_PROGRESS. [Validasi setting](../backend/internal/kanban/service.go#L128) menerima batas 1–50. Penegakan atomik saat dua pengguna mengambil slot terakhir belum ditemukan di jalur yang diperiksa. | Antrean review dan pekerjaan terblokir dapat tidak terlihat dalam angka WIP. | MK-02, MK-14 |
| G06 | [Definisi MCP](../backend/internal/kanban/mcp.go#L960) menerima FR, ADR dan mockup saat pembuatan, tetapi pembaruan tidak menawarkan relasi yang sama. CANCELLED juga tidak tercantum dalam enum pembaruan. [Input Go](../backend/internal/kanban/types.go#L351) membedakan ERD/API dan ADR yang dipatuhi. | Mengganti file desain dapat meninggalkan tautan lama. Agen tidak punya jalur pembatalan setara. | MK-08, MK-09 |
| G07 | [Pemeriksaan versi](../backend/internal/kanban/postgres_repo.go#L821) berlaku saat expectedVersion positif. [MCP](../backend/internal/kanban/mcp.go#L992) menerima versi opsional untuk update. Validasi keberadaan idempotencyKey belum membuktikan replay aman di semua jalur. | Dua perubahan bersamaan perlu skenario khusus untuk membuktikan tidak terjadi penimpaan atau duplikasi. | MK-03, MK-06 |
| G08 | [SSE](../frontend/src/features/projects/use-project-events.ts#L89) memicu invalidasi kueri proyek. [Filter](../frontend/src/features/projects/kanban-board-panel.tsx#L1184) tersedia untuk sprint, assignee dan label. [CSS](../frontend/src/styles/app.css#L586) menyediakan scroll horizontal enam kolom. | Perlu menjaga posisi scroll, fokus dan target saat data berubah. Bukan alasan membangun ulang SSE atau filter. | MK-05, MK-06, MK-12 |
| G09 | [Analitik](../backend/internal/kanban/scrum_analytics.go#L94) menjumlahkan SP dalam sprint aktif atau seluruh kartu nonbatal saat tidak ada sprint aktif. | Dua batch terpisah 3 dan 21 SP dapat terlihat sebagai total 24 SP. Angka itu tidak menjelaskan kapasitas satu batch. | MK-10, MK-14 |

**Pertahankan** ID tiket, detail dan checklist, role proyek, versioning, lease agen, dependensi, notifikasi SSE, sprint, arsip, relasi spesifikasi serta ekspor Markdown. Gunakan kembali jalur transaksi yang sah. Jangan menyelesaikan G01 dengan menyimpan urutan pribadi di browser sebagai urutan tim.

## 2. Cara kerja Kanban

Menurut [The Kanban Guide, Mei 2025](https://kanbanguides.org/the-kanban-guide/2025.5/), tim perlu mendefinisikan alur, mengelola pekerjaan aktif, dan memperbaiki alur berdasarkan data. Implikasi untuk Mini Kanban berikut merupakan usulan produk.

| Konsep | Keputusan desain | Contoh |
|---|---|---|
| Unit kerja | Satu kartu punya satu hasil yang dapat ditinjau, kriteria penerimaan, pemilik dan jenis bukti. | Pisahkan persetujuan desain dari implementasi engine. |
| Kebijakan eksplisit | Header kolom menjelaskan syarat masuk, keluar, dan siapa yang berwenang. | Klik angka Ready untuk melihat syarat kesiapan. |
| Sistem tarik | Pelaksana mengambil pekerjaan siap saat kapasitas tersedia. Prioritas tinggi tidak membatalkan dependensi. | Jika kapasitas habis, tawarkan daftar kartu yang perlu dituntaskan. |
| Batas WIP | Bedakan batas pekerjaan aktif, jumlah pekerjaan yang telah dimulai, dan anggaran SP. Tampilkan denominator beserta cakupannya. | Satu kartu menunggu review tetap dihitung dalam alur walau lease dilepas. |
| Umpan balik | Tampilkan usia, waktu terblokir, pemilik hambatan dan jadwal tinjau ulang. | Review tertua terlihat sebelum tim mengambil kartu baru. |
| Perbaikan | Saat retrospektif, ubah satu kebijakan, catat periode dan bandingkan hasil. | Ukur dampak batas review terhadap waktu penyelesaian. |

**Profil proyek yang diusulkan**

- **Tim umum** dapat memakai Kanban tanpa sprint atau SP. Batas dan persyaratan bukti mengikuti pengaturan proyek.
- **Satu pelaksana** memakai satu kartu aktif, maksimum 21 SP per batch, satu tiket berat atau maksimal empat tiket ringan berurutan. Definisi ringan harus eksplisit, misalnya label yang disetujui planner. SP kosong berarti belum diestimasi. Jangan menebak bahwa angka nol selalu berarti ringan.
- **Persetujuan bertahap** menambahkan kartu keputusan manusia. Contoh urutan PRD → desain → ERD logis → persetujuan pemilik → core engine. Perubahan pada revisi yang disetujui memicu pemeriksaan dampak.

Profil dapat dipadukan. Jangan menjadikan batas 21 SP atau satu pelaksana sebagai aturan global. Jika proyek memakai batas WIP ketat, kartu yang sudah mulai dan berstatus BLOCKED atau IN_REVIEW tetap memakai slot sampai selesai atau dilepas secara sah. Kartu persetujuan yang menunggu prasyarat dan belum pernah mulai tidak menghabiskan slot.

## 3. Desain papan interaktif

### 3.1 Susunan halaman

Papan menjadi tampilan utama saat membuka proyek. Navigasi sekunder menampung backlog, spesifikasi, desain, keputusan, laporan dan pengaturan. Buka detail kartu pada panel kanan tanpa kehilangan filter, URL kartu, posisi kolom atau konteks fokus.

```text
Operasi Niaga    /    Papan                 Cari kode atau judul…    + Kartu
Sprint aktif ▾    Penanggung jawab ▾    Label ▾    Urutan manual ▾    Reset
Aktif 1/1   ·   Dalam alur 3   ·   Review tertua 2 hari   ·   Tersambung

Backlog  8      Siap  2       Dikerjakan 1/1   Terblokir 1   Review 1   Selesai 4
┌───────────┐   ┌───────────┐ ┌──────────────┐ ┌───────────┐
│⋮⋮  MK-42 ⋯│   │⋮⋮  MK-21 ⋯│ │⋮⋮  MK-18    ⋯│ │  MK-14   ⋯│
│Atur label │   │Uji impor  │ │Editor sumber │ │Izin akses │
│3 SP · Ana │   │5 SP · Rafi│ │8 SP · Naya   │ │Menunggu IT│
└───────────┘   └───────────┘ └──────────────┘ └───────────┘
                ━━━━━━━━━━━━━  ← posisi sisip ketika kartu diseret
```

Data contoh di atas memakai batas satu kartu **Dikerjakan** dan tiga kartu dalam alur. Tampilkan judul lengkap saat membuka detail. Jangan mengandalkan warna untuk menjelaskan status, larangan atau perubahan.

- **Desktop**. Header dan nama kolom tetap terlihat. Papan boleh bergulir horizontal di dalam wilayahnya. Scroll vertikal mengikuti kolom yang dituju. Tampilan ringkas menyembunyikan detail sekunder.
- **Tablet**. Pertahankan kolom aktif dan sebagian kolom berikut. Panel detail dapat ditutup dengan Esc atau tombol Kembali.
- **Ponsel**. Satu kolom aktif dengan pemilih status dan jumlah kartu. Menu **Pindahkan** memuat tujuan dan posisi. Jangan mengharuskan pengguna menyeret melewati enam layar.
- **Kartu**. Pisahkan pegangan seret, tombol judul dan menu. Selalu tampilkan kode, judul, pemilik serta satu indikator paling penting. Prioritaskan hambatan, konflik spesifikasi, lalu usia. Checklist dan tautan lengkap berada di detail.
- **Kontrol**. Bedakan kondisi normal, hover, ditekan, fokus keyboard dan nonaktif. Tampilkan fokus yang tidak tertutup header. Pegangan memakai kursor grab saat siap dan grabbing saat diseret. Tombol aktif memakai pointer. Sertakan alasan yang bisa dibaca tanpa hover saat kontrol tidak tersedia.
- **Keadaan kosong**. Bedakan proyek kosong, kolom kosong yang bisa menerima kartu, hasil filter kosong, akses ditolak dan gagal memuat. Tawarkan tindakan yang sesuai untuk masing-masing.

### 3.2 Satu tindakan, tiga cara

| Langkah | Mouse atau sentuhan | Keyboard atau menu |
|---|---|---|
| Mulai | Seret dari pegangan. Klik judul membuka detail. Sentuhan di badan kartu tetap menggulir. | Tab ke tombol Pindahkan, Enter membuka pemilih kolom dan posisi. |
| Pilih tujuan | Sorot kolom sah. Tampilkan garis sisip serta ruang sebesar kartu. Alasan larangan terlihat pada kolom lain. | Pilih kolom, kemudian Awal, Akhir, Sebelum kartu, atau Sesudah kartu. Opsi tidak sah menjelaskan alasannya. |
| Konfirmasi | Lepaskan di posisi tujuan. Pelepasan di luar papan membatalkan. | Enter pada tombol konfirmasi. Esc membatalkan dan mengembalikan fokus. |
| Validasi | Bila butuh bukti atau alasan, buka formulir sebelum mengirim. | Fokus pertama pada judul formulir, lalu field wajib. Pertahankan isian jika validasi gagal. |
| Hasil | Tampilkan Menyimpan, lalu posisi final dari server. | Umumkan hasil melalui status yang dapat dibaca pembaca layar. Fokus kembali ke kartu atau ringkasan filter. |

Usulan awal untuk diuji adalah ambang gerak mouse 6 px dan tekan tahan 300 ms khusus pegangan sentuh. Gulir otomatis hanya saat mendekati tepi, berhenti saat batal atau kehilangan fokus. Gunakan penanda statis saat pengguna memilih pengurangan gerakan. Kontrol sentuh ditargetkan 44 × 44 px. Ini target desain produk.

Contoh pengumuman pembaca layar saat berhasil adalah “TASK-42 dipindahkan ke Siap, posisi 2 dari 5”. Saat gagal, misalnya “Perpindahan dibatalkan. TASK-23 sudah dipindahkan Rafi. Pilih posisi baru.” Umumkan perubahan bermakna satu kali. Hindari membacakan setiap gerakan pointer atau seluruh papan setelah SSE masuk.

Rujukan aksesibilitas — [WCAG 2.2 tentang alternatif tanpa menyeret](https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements.html), [operasi keyboard](https://www.w3.org/WAI/WCAG22/Understanding/keyboard.html), dan [pesan status](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html). Pengguna pointer juga harus bisa memindahkan kartu dengan klik biasa.

### 3.3 Aturan posisi dan kegagalan

- Dalam kolom yang sama, ubah urutan saja. Jangan mengganti pemilik, status, lease, waktu mulai atau bukti.
- Saat sortir otomatis aktif, matikan pengurutan manual dan tawarkan **Gunakan urutan manual**. Pindah status tetap tersedia. Tampilkan posisi sesuai aturan sortir.
- Saat difilter, gunakan ID tetangga aktual. “Sebelum MK-23” berarti tepat sebelum MK-23 dalam urutan bersama. Jika tetangga tidak ada, minta konfirmasi untuk “Akhir kolom penuh”. Jangan menerjemahkan indeks tampilan menjadi posisi global.
- Jika hasil perpindahan keluar dari filter, tampilkan “MK-42 dipindahkan ke Siap dan tersembunyi oleh filter” beserta **Lihat kartu**.
- Bila kapasitas habis, tampilkan “Dikerjakan penuh, 1 dari 1. Tinjau MK-18 sebelum mulai.” Bila kode kartu tidak boleh dilihat, tampilkan hanya alasan umum.
- Tawarkan **Urungkan** untuk perpindahan biasa yang masih sah. Kirim operasi balik berversi. Keputusan reviewer, persetujuan, pembatalan dan tindakan dengan efek eksternal memerlukan prosedur tersendiri.

## 4. Aturan perpindahan

Tabel ini mengusulkan satu kebijakan yang dipakai bersama oleh tombol, drag-and-drop, keyboard, API, dan MCP. Baris bertanda *baru* perlu keputusan produk karena melampaui diagram saat ini di [PRD §4.3](PRD.md#L196).

| Dari | Ke | Syarat dan akibat |
|---|---|---|
| BACKLOG | READY | Tujuan dan kriteria jelas, relasi wajib valid, estimasi sesuai profil, kapasitas batch cukup. Dependensi yang belum selesai mengikuti kebijakan kesiapan proyek. |
| READY | BACKLOG *baru* | Belum pernah mulai. Lepaskan alokasi batch yang dibatalkan. |
| READY | IN_PROGRESS | Periksa izin, semua prasyarat, revisi persetujuan, slot dan kepemilikan secara atomik. Catat mulai pertama sekali saja. |
| IN_PROGRESS | READY | Pelepasan eksplisit dengan alasan. Jangan menghapus waktu mulai atau riwayat kerja. Bedakan slot aktif dari pekerjaan yang masih berjalan dalam alur. |
| IN_PROGRESS | BLOCKED | Wajib ada penyebab, pihak yang dapat membantu dan langkah penyelesaian. Lepaskan lease eksekusi, pertahankan penanggung jawab. |
| BLOCKED | READY | Penyebab selesai. Konflik ADR atau keputusan wajib harus benar-benar diselesaikan oleh pihak berwenang. |
| IN_PROGRESS | IN_REVIEW | Validasi bukti yang sesuai jenis tugas dan hentikan lease eksekusi. Tunjuk reviewer jika diwajibkan. |
| IN_REVIEW | IN_PROGRESS | Reviewer memberikan alasan revisi. Validasi ulang slot. Jangan menghapus bukti review sebelumnya. |
| IN_REVIEW | DONE | Semua kriteria dan DoD terpenuhi, bukti valid, persetujuan sesuai revisi dan tidak ada konflik aktif. |
| BACKLOG atau READY | CANCELLED | Konfirmasi alasan dan tampilkan dampak pada dependensi. Batalkan tanpa menghapus tiket. |
| CANCELLED | BACKLOG *baru* | Pulihkan tanpa mengaktifkan lease, jadwal atau persetujuan sebelumnya. Periksa lagi relasi dan kapasitas sebelum Ready. |
| DONE | BACKLOG *baru* | Buka ulang dengan alasan dan hak khusus. Simpan waktu penyelesaian awal dan catat siklus baru. Jika pekerjaan lanjutan berbeda, buat tiket terkait. |

Semua perpindahan lain ditolak secara default. Pembatalan pekerjaan yang sudah berjalan memerlukan proses penghentian eksplisit. Mengarsipkan kartu tidak boleh dianggap menghentikan proses eksternal. Perubahan ADR oleh sistem memakai jalur dampak tersendiri. Kartu keputusan yang belum siap dapat tetap di Backlog dengan indikator “Menunggu prasyarat”.

**Kebuntuan yang perlu dicegah.** Jika batas alur satu dan kartu terblokir memerlukan pekerjaan baru, jangan menyamarkan hambatan dengan memindahkan kartu ke Backlog. Izinkan pemilik mengesahkan pengecualian sementara yang memiliki alasan dan tanggal berakhir, atau pecah pekerjaan penghambat sesuai kebijakan. Melanjutkan kartu yang masih terhitung dalam WIP tidak boleh mengambil slot kedua.

**Bukti menurut jenis pekerjaan**

| Jenis | Bukti minimum sebelum selesai | Yang tidak boleh dijadikan bukti |
|---|---|---|
| Dokumen | Artefak aktual, revisi, daftar kriteria dan hasil review | Nama file fiktif atau pernyataan otomatis |
| Desain | File, halaman, ID node, state dan hasil review sesuai lingkup | Jumlah frame sebagai pengganti hasil uji pengguna |
| Kode | File aktual, unit yang dijalankan, hasil dan batas verifikasi | SHA rekaan, tanda sukses tanpa hasil, atau klaim UAT dari unit |
| Keputusan | Identitas pemberi keputusan yang berwenang, waktu, lingkup, versi artefak | Centang agen atas nama pemilik |
| UAT | Kandidat, lingkungan, skenario, hasil, pengecualian dan keputusan manusia | Status Done pada kartu pengembangan |

**Perbaikan pertama**. Hapus pengisian bukti otomatis dari aksi perpindahan. Untuk perpindahan biasa, jangan kirim field bukti. Untuk review, tampilkan formulir jika bukti belum ada. Tandai bukti terdahulu yang persis menyerupai nilai bawaan untuk ditinjau, tanpa diam-diam menghapus atau mengesahkannya.

## 5. Kontrak aplikasi

### 5.1 Pemindahan dan penyimpanan urutan

Contoh berikut merupakan usulan bentuk operasi internal. Nama endpoint dan skema final belum diputuskan. UI dan MCP mengirim niat pengguna ke layanan Go yang sama.

```json
{
  "taskCode": "TASK-42",
  "expectedVersion": 7,
  "fromStatus": "BACKLOG",
  "toStatus": "READY",
  "placement": { "before": "TASK-23" },
  "expectedOrderVersion": 12,
  "idempotencyKey": "demo-move-42-07"
}
```

1. Tentukan proyek dan aktor melalui konteks terotorisasi. Jangan menerima projectId, tenantId, role atau identitas reviewer dari argumen tool agen.
2. Cari hasil operasi sebelumnya untuk kombinasi proyek, aktor, operasi dan kunci. Payload sama mengembalikan hasil yang sama setelah pengecekan akses. Payload berbeda dengan kunci yang sama ditolak.
3. Kunci sumber daya yang diperlukan dalam urutan konsisten. Periksa versi kartu, revisi urutan, status asal, tujuan, posisi tetangga, kapasitas, izin, dependensi dan lease di transaksi yang sama.
4. Simpan posisi stabil per proyek dan kolom. Pilihan awal berupa bilangan dengan jarak antarnilai. Sisipkan di celah yang tersedia. Bila habis, rapikan urutan kolom dalam transaksi. Gunakan ID stabil sebagai pemecah seri. Urutan awal mengikuti waktu pembuatan lalu ID.
5. Tulis perubahan status, urutan, versi, bukti terkait, audit dan hasil idempotensi bersama. Jangan menambah versi untuk drop tanpa perubahan. Kembalikan kartu dan revisi aktual. Kirim pemberitahuan sesudah commit.
6. Bila respons hilang, periksa hasil dengan kunci yang sama. Jika kepastian belum tersedia, tampilkan “Memeriksa hasil” dan jangan menampilkan sukses. SSE yang terlambat tidak boleh menimpa versi baru.

| Pilihan | Kelebihan | Konsekuensi |
|---|---|---|
| Nomor rapat 1, 2, 3 | Sederhana untuk papan kecil | Banyak baris ditulis ulang saat menyisipkan di awal |
| Nomor berjarak | Mudah diurutkan dan perlu sedikit perubahan pada pemindahan biasa | Butuh penataan ulang sesekali saat celah habis |
| Kunci urut pecahan berbasis teks | Menangani sisipan berulang dengan sedikit perubahan tetangga | Perlu aturan pembanding, panjang kunci dan strategi pemadatan yang disepakati |

**Rekomendasi awal** — nomor berjarak dengan revisi urutan tingkat papan untuk implementasi pertama. Jika pengukuran menunjukkan terlalu banyak konflik antarkolom yang tidak terkait, pisahkan revisi per kolom. Jangan memilih pustaka drag-and-drop sebelum memeriksa dukungan React 19, keyboard, sentuhan, scroll bertingkat, lisensi dan biaya pemeliharaan.

### 5.2 Kesetaraan UI, API dan MCP

| Kemampuan | Perubahan yang diusulkan |
|---|---|
| Membaca kapabilitas | Tampilkan status asal, tujuan yang diizinkan, alasan penolakan, sisa kapasitas dan tindakan yang memerlukan persetujuan. Server tetap memeriksa saat eksekusi. |
| Edit tanpa pindah | Pisahkan pembaruan isi dari transisi. Perbaikan typo tidak boleh mengubah lease, kategori, hasil review atau tanggal selesai. |
| Relasi | Sediakan operasi tambah, lepas dan ganti FR, ADR terkait, mockup, ERD dan API. Bedakan ADR yang ditautkan dari ADR yang dipatuhi saat implementasi. Field absen berarti tetap. Pengosongan membutuhkan maksud eksplisit. |
| FigCraft | Identitas artefak stabil di luar nama file dan nomor node. Pindah file dengan pratinjau dampak, pemetaan node, konflik, validasi, lalu simpan secara atomik. Arsip keluarkan dari daftar aktif dan kapsul agen. |
| Pengarsipan | Sediakan pembatalan dan pemulihan melalui MCP hanya jika scope mengizinkan. Tampilkan hambatan tanggungan. Jangan memberi agen hak menyetujui sendiri. |
| Pengelolaan massal | Pratinjau per kartu, versi yang dibaca, efek samping dan alasan penolakan. Pilih mode semua-atau-batal untuk migrasi relasi. Mode hasil parsial hanya untuk tindakan independen. |
| Lease | Bedakan assignee, pemegang lease dan reviewer. Tampilkan waktu tersisa, perpanjang, lepas, dan ambil alih oleh pihak berwenang dengan alasan. Lease yang kedaluwarsa tidak menandakan pekerjaan selesai. |
| Rilis klien | Tampilkan versi layanan, kemampuan tool dan versi kontrak agar pengguna tahu bila UI, MCP dan server belum selaras. |

Pertahankan pemisahan modul sesuai [aturan repo](../AGENTS.md). Bila kontrak berubah, sinkronkan registri backend, [endpoint frontend](../frontend/src/core/api/endpoints.ts), [schema](../frontend/src/core/api/schemas.ts), pengujian kontrak, [dokumentasi API](../frontend/docs/API-CONTRACT.md) dan definisi MCP. Rencanakan kompatibilitas klien lama sebelum mewajibkan versi untuk semua mutasi.

### 5.3 Sinkronisasi dan kolaborasi

```mermaid
sequenceDiagram
    participant U as Pengguna
    participant B as Papan
    participant S as Service Go
    participant D as PostgreSQL
    U->>B: Pindahkan TASK-42 sebelum TASK-23
    B->>S: Niat, versi dan kunci operasi
    S->>D: Periksa akses, batas dan posisi dalam transaksi
    alt Diterima
        D-->>S: Commit dan versi baru
        S-->>B: Posisi aktual dan revisi
        S-->>B: Event perubahan untuk klien terkait
        B-->>U: Kartu berpindah dan fokus kembali
    else Konflik atau syarat belum lengkap
        D-->>S: Tanpa perubahan
        S-->>B: Alasan dan versi terbaru yang boleh dilihat
        B-->>U: Tampilkan keadaan server dan pertahankan draf
    end
```

Jika pembaruan tiba saat kartu sedang diseret, jangan memindahkan target secara mendadak di bawah pointer. Tandai data berubah dan periksa ulang sebelum drop. Untuk kartu yang diarsipkan atau akses yang dicabut, batalkan interaksi. Setelah koneksi pulih, segarkan snapshot dan pertahankan filter yang masih sah. Saat offline, izinkan membaca data yang masih berhak diakses dan menyusun draf. Tahan mutasi status sampai terhubung kembali.

## 6. Backlog usulan

Angka SP adalah estimasi awal untuk diskusi tim. Tiap tiket mencakup unit test aturan yang berubah. Kolom “Bukti penerimaan” menjelaskan hasil yang perlu dibuktikan saat verifikasi diizinkan. Belum ada tiket yang dibuat atau dinyatakan selesai.

| ID | Prioritas | Pekerjaan | SP | Prasyarat | Bukti penerimaan |
|---|---|---|---:|---|---|
| MK-01 | P0 | Hentikan bukti otomatis dan tampilkan formulir review | 5 | — | Tidak ada path buatan. Bukti kosong tidak meloloskan review. |
| MK-02 | P0 | Satukan aturan transisi, akses, WIP dan claim | 8 | MK-01 | Matriks transisi untuk UI dan MCP sama. Slot terakhir hanya dimenangkan satu aktor. |
| MK-03 | P0 | Simpan urutan, versi dan hasil idempotensi | 8 | MK-02 | Posisi bertahan setelah reload. Pengulangan request tidak menggandakan perubahan. |
| MK-04 | P0 | Tambah menu Pindahkan, tindakan kartu dan keyboard | 5 | MK-03 | Semua target sah dan posisi bisa dicapai tanpa menyeret. |
| MK-05 | P0 | Drag-and-drop pointer dan sentuhan, garis sisip dan scroll tepi | 8 | MK-04 | Pindah lintas kolom, urut ulang dan batal bekerja pada daftar panjang. |
| MK-06 | P0 | Pulihkan konflik, timeout dan SSE selama mutasi | 5 | MK-03 | Tidak ada rollback yang menimpa versi baru atau sukses palsu. |
| MK-07 | P0 | Lengkapi Block, Unblock, minta revisi dan lepas lease | 5 | MK-02 | Alasan wajib. Kartu terblokir tidak bisa langsung selesai. |
| MK-08 | P1 | Selaraskan edit relasi, cancel dan restore lintas UI/MCP | 8 | MK-02, MK-07 | Ubah relasi tanpa membuat ulang tiket. Aksi tanpa hak ditolak. |
| MK-09 | P1 | Kelola siklus hidup desain dan perbaikan tautan massal | 8 | MK-08 | Pindahkan 32 referensi sintetis dengan pratinjau. Satu konflik membatalkan seluruh migrasi. |
| MK-10 | P1 | Tambah profil kebijakan dan perencanaan batch | 5 | MK-02 | Profil satu pelaksana memisahkan batas WIP, SP, jumlah tiket dan pekerjaan berat. |
| MK-11 | P1 | Persetujuan manusia atas revisi dan tampilan dependensi | 8 | MK-08, MK-10 | Revisi baru membatalkan validitas keputusan terkait. Siklus dependensi ditolak. |
| MK-12 | P1 | Pencarian kode/judul, filter tersimpan dan tampilan daftar ponsel | 5 | MK-04 | Tautan kartu dapat dibuka langsung. Filter dan fokus pulih setelah kembali. |
| MK-13 | P1 | Komentar, mention, penugasan reviewer dan kotak masuk | 5 | MK-07 | Notifikasi tidak ganda. Isi privat tidak muncul setelah akses dicabut. |
| MK-14 | P1 | Ukur alur, usia kartu dan hambatan per periode | 8 | MK-02, MK-07 | Angka dapat dihitung ulang dari perubahan status, termasuk pembukaan ulang. |
| MK-15 | P1 | Pratinjau edit massal, ekspor aman dan pemulihan konfigurasi | 8 | MK-08 | Pratinjau menampilkan konflik. Ekspor tidak memuat rahasia atau path lokal. |
| MK-16 | P2 | Swimlane per tim, epic atau layanan mendesak | 5 | MK-05, MK-12 | Perubahan lane tidak mengubah assignee atau status tanpa konfirmasi. |
| MK-17 | P2 | Kolom tersuai dan pemetaan status antartemplate | 8 | MK-10, MK-14 | Menghapus kolom berisi kartu meminta pemetaan. Riwayat metrik tetap dapat dibaca. |
| MK-18 | P2 | Otomasi aturan dengan simulasi dan pembatasan loop | 8 | MK-11, MK-15 | Satu event tidak memicu siklus aturan. Keputusan manusia tidak dapat diotomasi. |
| MK-19 | P2 | Tampilan lintas proyek berbasis izin pengguna | 8 | MK-12, MK-14 | Jumlah, pencarian dan aktivitas hanya mencakup proyek yang berhak dilihat. |
| MK-20 | P2 | Mode papan besar dan riwayat panjang | 8 | MK-05, MK-06, MK-14 | Pemuatan bertahap menjaga jangkar scroll dan target keyboard. Uji skala menunggu izin tersendiri. |

**Urutan praktis untuk satu pelaksana**. Kerjakan MK-01 → MK-02 → MK-03 → MK-04 → MK-05 → MK-06 → MK-07. Demonstrasikan perpindahan yang persisten melalui menu sebelum memasang gesture. Rilis papan interaktif setelah seluruh P0 lulus. Jika diterapkan batas maksimum 21 SP, pecah P0 menjadi beberapa batch. Batas maksimum bukan target yang harus dipenuhi. Satu tiket berat menempati batch sendiri.

**Jangan ikutkan dalam rilis pertama**. Kolom bebas, Gantt lintas portofolio, penjadwalan otomatis oleh AI, pengiriman notifikasi eksternal dan edit offline yang langsung dieksekusi saat tersambung. Nilai kembali setelah data penggunaan menunjukkan masalah yang perlu diatasi.

## 7. Skenario penerimaan dan kasus batas

Fixture minimum berupa dua proyek sintetis, dua anggota, satu viewer, satu reviewer berwenang, satu agen berizin terbatas, dua kolom yang dapat diurutkan dan tiga kartu bertetangga. Pakai jam terkendali untuk lease dan metrik. Setiap kasus ditulis sebagai kondisi, tindakan dan hasil yang diharapkan.

| ID | Tiket | Kondisi dan tindakan | Hasil yang harus terlihat |
|---|---|---|---|
| Q01 | MK-03 | Urutan A–B–C. Pindahkan C sebelum A, lalu muat ulang. | C–A–B di dua klien. Waktu mulai, assignee dan status tidak berubah. |
| Q02 | MK-05 | Seret ke kolom kosong, lalu sisipkan kartu lain di awal dan akhir. | Indikator tepat, tidak ada kartu hilang atau rangkap. |
| Q03 | MK-05 | Geser sedikit saat membuka kartu, tekan Esc, lepas di luar, atau terima pointercancel. | Klik tetap membuka detail. Pembatalan tidak mengirim mutasi. |
| Q04 | MK-04 | Gunakan keyboard saja, lalu ulangi dengan klik tanpa menyeret. | Tujuan dan posisi identik. Fokus serta pesan hasil dapat ditemukan. |
| Q05 | MK-05 | Gulir daftar panjang memakai jari lalu seret dari pegangan ke tepi. | Gulir alami tetap bekerja. Auto-scroll berhenti saat batal. |
| Q06 | MK-12 | Filter menyembunyikan B dalam A–B–C. Sisipkan D sebelum C. | Urutan bersama A–B–D–C. Filter tidak mengubah posisi B. |
| Q07 | MK-12 | Urutkan berdasarkan prioritas lalu coba menyisipkan manual. | Ada penjelasan dan pilihan kembali ke urutan manual. |
| Q08 | MK-02 | Dua klien mengambil kartu berbeda untuk satu slot tersisa. | Tepat satu berhasil. Klien lain mendapat jumlah terbaru dan alasan. |
| Q09 | MK-02 | Kartu aktif tersembunyi oleh filter “Milik saya”. | Filter tidak membuka kapasitas proyek tambahan. |
| Q10 | MK-06 | Tetangga dipindahkan pengguna lain sebelum drop. | Tolak posisi basi, tampilkan urutan terbaru, minta pemilihan ulang. |
| Q11 | MK-06 | Commit sukses, respons hilang, klien mengulang dengan kunci sama. | Satu perubahan dan satu catatan tindakan. Payload berbeda ditolak. |
| Q12 | MK-06 | SSE mendahului respons atau tiba dua kali dengan versi lebih lama. | Versi terbaru bertahan. Tidak ada kartu duplikat atau toast ganda. |
| Q13 | MK-07 | Lease agen habis lalu diambil pihak lain. Agen pertama mencoba submit. | Tolak perubahan pemegang lama. Draf tetap dapat disalin jika akses masih sah. |
| Q14 | MK-01 | Kartu tanpa bukti dipindahkan ke Review. | Formulir muncul. Batal mempertahankan status dan tidak membuat bukti. |
| Q15 | MK-02 | Seret langsung dari Backlog ke Done atau dari Blocked ke Review. | Tolak pada semua jalur. Jelaskan tahapan yang belum dilalui. |
| Q16 | MK-07 | Reviewer meminta revisi setelah hasil dinilai tidak sesuai. | Alasan tercatat, bukti sebelumnya terbaca, kapasitas diperiksa lagi. |
| Q17 | MK-08 | Arsipkan prasyarat yang masih dibutuhkan, kemudian pulihkan. | Tampilkan tanggungan. Kartu turunan tidak dianggap lolos. Pemulihan tidak mengambil lease. |
| Q18 | MK-09 | File desain dipindah, satu node hilang dan satu kartu berubah versi. | Laporkan dua masalah sebelum publikasi. Tidak ada pembaruan parsial tersembunyi. |
| Q19 | MK-10 | Batch ringan berjumlah tepat 21 SP, lalu tambah satu poin atau tiket kelima. | Batas tepat diterima. Pelanggaran SP dan jumlah kartu memiliki alasan berbeda. |
| Q20 | MK-10 | Gabungkan satu tiket berat dengan tiket lain atau isi SP kosong. | Profil ketat menolak batch gabungan atau meminta estimasi. Proyek umum tetap mengikuti profilnya. |
| Q21 | MK-11 | Desain berubah setelah persetujuan PRD, desain dan ERD. | Gate terkait ditandai perlu ditinjau ulang. Persetujuan lama tidak berlaku untuk revisi baru. |
| Q22 | MK-11 | A bergantung pada B, B pada C, lalu C hendak bergantung pada A. | Tolak dan tampilkan rantai siklus yang boleh dilihat. |
| Q23 | MK-13 | Anggota kehilangan akses saat detail dan komentar masih terbuka. | Tutup detail, hentikan pembaruan dan jangan tampilkan isi privat dalam notifikasi. |
| Q24 | MK-14 | Kartu selesai, dibuka ulang dan selesai lagi pada periode yang sama. | Pisahkan jumlah kartu unik, kejadian selesai dan pekerjaan ulang. |
| Q25 | MK-15 | Satu item tidak valid dalam perubahan massal atomik. | Nol perubahan, daftar alasan per item dan opsi perbaiki pratinjau. |
| Q26 | MK-16 | Seret kartu antar-swimlane saat grouping bersifat tampilan saja. | Jangan mengubah pemilik secara diam-diam. |
| Q27 | MK-17 | Kolom tujuan dinonaktifkan selama pengguna menyeret kartu. | Batalkan perpindahan dan muat kebijakan terbaru. |
| Q28 | MK-18 | Dua aturan otomatis akan saling memicu. | Hentikan rantai dan catat penyebab tanpa memproses ulang tindakan. |
| Q29 | MK-19 | Dua proyek punya TASK-1. Pengguna hanya berhak pada satu proyek. | Hasil, jumlah dan tautan tidak mengungkap proyek lain. |
| Q30 | MK-20 | Kartu tujuan belum dimuat atau keluar dari viewport. | Menu posisi tetap tersedia. Jangan menganggap akhir halaman sama dengan akhir kolom. |
| Q31 | MK-02 | Viewer mencoba memindahkan kartu atau anggota kehilangan hak saat drag berlangsung. | Hak diperiksa ulang. Tidak ada mutasi atau perubahan urutan. |
| Q32 | MK-08 | Agen memperbarui judul tanpa menyertakan daftar relasi. | Pertahankan relasi dan bukti. Pelepasan memerlukan operasi eksplisit. |

## 8. Peluncuran dan pengukuran

### Verifikasi bertahap

1. **Unit terisolasi selama development**. Uji tabel transisi, penempatan, perhitungan WIP, kewenangan, perubahan revisi dan kalkulasi metrik dengan data di memori. Sertakan kasus penolakan dan kondisi yang seharusnya diterima.
2. **Verifikasi akhir saat diizinkan**. Jalankan pemeriksaan backend dan frontend sesuai aturan repo, kontrak API/MCP, integrasi PostgreSQL sintetis, persaingan dua sesi, replay, SSE, keyboard, pembaca layar, sentuhan dan regresi. Simpan hasil per skenario. Jangan menjalankan uji beban tanpa persetujuan.
3. **UAT**. Minta peserta memprioritaskan tiga kartu, mengatasi kolom penuh, mengajukan review, mengembalikan revisi dan memperbaiki tautan desain. Catat kegagalan menurut metode input. Hentikan peluncuran jika ada perubahan tanpa hak, kehilangan kartu, bukti fiktif atau urutan yang tidak konsisten setelah sinkronisasi.
4. **Aktivasi terbatas**. Aktifkan pada satu proyek uji terlebih dahulu. Pisahkan sakelar pengurutan manual dan gesture. Jika gesture bermasalah, nonaktifkan gesture dan pertahankan menu serta posisi tersimpan. Jika konsistensi data bermasalah, hentikan mutasi terdampak, rekonsiliasi data, lalu buka kembali setelah verifikasi. Jangan menghapus posisi atau riwayat untuk rollback.

### Ukuran hasil

| Ukuran | Cara membaca |
|---|---|
| WIP alur | Kartu yang sudah mulai dan belum mencapai titik akhir. Sertakan waktu menunggu review dan hambatan. Bedakan dari slot Dikerjakan. |
| Throughput | Kartu unik yang selesai per periode. Laporkan pembukaan ulang dan pembatalan terpisah. |
| Usia pekerjaan | Waktu sejak mulai pertama untuk pekerjaan yang masih terbuka. Tampilkan usia terlama dan penyebab. |
| Cycle time | Waktu kalender dari mulai hingga selesai. Tampilkan median, persentil ke-85, ukuran sampel dan periode. Pisahkan siklus revisi. |
| Ekspektasi waktu layanan | Gunakan riwayat cycle time untuk menyatakan peluang penyelesaian dalam durasi tertentu. Tandai perkiraan awal bila sampel terbatas. |
| Keberhasilan interaksi | Hitung perpindahan yang dikonfirmasi server dibagi niat pindah yang dikirim. Pisahkan batal sukarela, penolakan aturan, konflik versi dan kegagalan teknis. |
| Kualitas review | Hitung kartu selesai dengan bukti yang dapat diperiksa, tiket dibuka ulang, dan waktu tunggu reviewer. |

Catat ID tindakan internal, jenis input, hasil, alasan berkode dan durasi secukupnya. Hindari judul privat, teks komentar, isi dokumen, credential dan path lokal dalam telemetri. Tampilkan data yang belum diukur sebagai **belum diukur**. Jumlah story point tidak cukup untuk menyatakan persentase produk selesai.

### Keputusan sebelum implementasi

| Keputusan | Usulan awal | Pemilik |
|---|---|---|
| WIP untuk proyek yang sudah ada | Pertahankan batas kolom saat ini, tampilkan WIP alur secara terpisah, tawarkan migrasi profil dengan pratinjau. | Pemilik proyek |
| Hak mengurutkan ulang | Anggota yang boleh mengubah kartu dapat mengurutkan sesuai kebijakan proyek. Viewer memakai filter pribadi. | Pemilik proyek |
| Pembukaan ulang | Wajib alasan, catat siklus baru dan pertahankan bukti sebelumnya. | Pemilik produk |
| Persetujuan | Identitas manusia dan revisi artefak harus cocok. Agen hanya menyiapkan permintaan. | Reviewer berwenang |
| Urutan default | Manual bersama per kolom. Sortir sementara merupakan preferensi tampilan. | Pemilik produk dan desain |

**Status dokumen** — usulan untuk dibahas. Belum ada perubahan aplikasi, migrasi, tiket baru, hasil pengujian runtime atau keputusan rilis dari dokumen ini.
