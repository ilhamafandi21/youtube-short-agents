# Kontrak Integrasi Paket Agent Produksi

Dokumen ini menetapkan batas integrasi untuk kandidat utama yang dipilih pada Tahap 2: [darkzOGx/youtube-automation-agent](https://github.com/darkzOGx/youtube-automation-agent).

## Bentuk deployment

Paket akan dijalankan sebagai layanan Node.js terpisah dari Go Control Plane dan Python Execution Service.

- Go menjadi satu-satunya Master Control Plane.
- React Dashboard berkomunikasi dengan Go, bukan langsung dengan paket agent.
- Paket agent berjalan pada jaringan internal Docker, dengan versi/commit dipatok.
- Python tetap tersedia untuk adapter AI/media tambahan.
- Database internal paket tidak digabung dengan PostgreSQL platform.

Belum menambahkan submodule, source code, image container, atau credential paket pada tahap ini.

## Alur job yang diwajibkan

1. Pengguna atau scheduler mengirim job ke Go API.
2. Go memeriksa saklar global, policy channel, kuota, batas biaya, dan approval.
3. Jika Master Orchestrator OFF, job ditolak dan tidak diteruskan ke paket.
4. Jika ON, Go mengirim job ke adapter paket.
5. Adapter mengembalikan ID job engine dan memetakan statusnya ke model job platform.
6. Artefak hasil disimpan/ditautkan ke asset storage platform.
7. Engine menjalankan quality/evidence gate otomatis. Konten yang gagal pemeriksaan atau memiliki klaim tanpa bukti masuk exception/review queue; konten yang lolos gate dapat bergerak otomatis sesuai channel policy.
8. Publishing worker platform hanya boleh mengunggah job yang policy-nya mengizinkan, channel masih aktif/terhubung, Master ON, batas harian belum tercapai, dan status engine menunjukkan review approved. Privacy default saat ini private.

Tidak boleh ada akses langsung dari UI ke endpoint engine yang dapat melewati pemeriksaan Go.

## Kontrak adapter yang akan dibuat setelah POC

| Operasi | Perilaku |
|---|---|
| `health()` | Memeriksa kesiapan engine dan dependensinya. |
| `capabilities()` | Mengembalikan fitur aktif, provider, mode lokal, dan batas yang diketahui. |
| `submit(job)` | Mengirim satu job yang sudah lolos policy Go. |
| `getStatus(engineJobId)` | Mengambil status, tahap pipeline, dan error yang aman ditampilkan. |
| `cancel(engineJobId)` | Membatalkan pekerjaan jika engine mendukungnya. Jika tidak, adapter harus menyatakan unsupported, bukan berpura-pura berhasil. |
| `resume(engineJobId)` | Melanjutkan job yang dapat dipulihkan jika engine mendukungnya. |
| `collectArtifacts(engineJobId)` | Mengambil video, thumbnail, naskah, metadata, sumber, dan bukti pemeriksaan. |

Adapter Go kini membuat workspace engine terpisah untuk setiap channel melalui `POST /api/workspaces` dengan `isolatedCredentials=true`, `approvalRequired=false` (auto-approval hanya untuk konten yang lolos quality/evidence gate upstream), dan `automationPaused=true`. Saat policy channel disimpan, Go juga menyinkronkan setting `approval_required` pada workspace lama melalui route internal tambahan yang ditambahkan oleh build-time patch; policy nonaktif atau auto-publish nonaktif mengembalikan approval gate engine. Build-time patch juga menyimpan `allow_ai_generated_media` per workspace dan membuat engine menyertakan `mediaProvenance` untuk stock assets Pexels/Pixabay (provider, external ID, source URL, creator, license) serta AI-generated assets (provider/model). Publisher Go memverifikasi provenance sebelum upload; AI-generated assets ditolak secara default sampai operator memberi consent terms pada policy channel. Workspace juga menerima `allow_autonomous_learning` yang hanya aktif saat channel policy enabled dan auto_generate aktif. Collector Go memanggil endpoint analytics/retention refresh untuk video nyata maksimal sekali per 24 jam (per reporting window, dengan backoff); ChannelLearningEngine menyimpan rekomendasi, lalu ContentStrategyAgent otomatis menyetujui hanya rekomendasi high-confidence untuk format/length/hook/title dengan minimal empat video pada kedua grup pembanding dan memasukkannya ke future plans. Job produksi wajib memilih channel berstatus active dengan workspace siap. Header `x-workspace-id` yang sama digunakan secara konsisten untuk submit, status, resume, cancel, dan pengambilan artefak. Workspace ID disimpan bersama metadata job; scheduler internal tetap dinonaktifkan. Dispatch produksi dilakukan di dalam transaksi yang mengunci row pengaturan Master Orchestrator sehingga perubahan OFF tidak dapat menyelinap di antara pemeriksaan policy dan pengiriman request. Endpoint publik paket yang terdokumentasi mencakup health, `POST /generate`, dan pembacaan status job. Rute pembatalan/resume, event streaming, serta detail channel harus diverifikasi dari API source dan tes integrasi sebelum kontrak ini dianggap lengkap.

## Aturan model dan biaya

Default POC:
- Teks: Ollama lokal melalui endpoint OpenAI-compatible.
- Narasi: layanan TTS lokal seperti Kokoro.
- Video: slideshow lokal dengan Chromium dan FFmpeg.
- Hosted image/video generation, paid TTS, OpenRouter, dan provider berbayar lain: tidak dikonfigurasi.
- API key provider berbayar tidak boleh tersedia di environment POC.
- Setiap provider yang akan diaktifkan harus memiliki label biaya, batas pemakaian, dan persetujuan konfigurasi.

Mode lokal tetap membutuhkan unduhan model dan resource CPU/GPU/disk. Riset online, stock footage, OAuth, dan YouTube API dapat menggunakan jaringan; jaringan bukan bukti bahwa semua tahap gratis.

## Kontrol scheduler

Paket memiliki scheduler internal. Pada integrasi, semua pemicu otomatis harus mengikuti kebijakan Go:
- Master Orchestrator OFF menghentikan dispatch job baru.
- Interval minimum produksi awal 2 jam, dapat dikonfigurasi di platform.
- Tidak ada jadwal internal paket yang boleh menghasilkan publikasi di luar policy platform.
- Jika scheduler internal tidak bisa dinonaktifkan atau dikendalikan dengan aman, paket tidak boleh dijalankan dalam mode otomatis; gunakan mode dispatch manual dari Go sampai ada solusi yang teruji.

## Keamanan

- API engine hanya bind ke jaringan internal Docker.
- API key engine disimpan melalui secret/environment lokal dan tidak masuk Git.
- Jangan expose port engine ke internet atau LAN secara default.
- OAuth YouTube memakai state sekali pakai, scope minimum, dan callback yang diverifikasi. Client secret serta refresh token disimpan pada credential/token store per-workspace engine dengan permission owner-only; tidak dikembalikan melalui API dan tidak disimpan pada tabel platform.
- Hak akses file engine dibatasi ke direktori data yang diperlukan.
- Input riset, URL, dokumen, media, dan skill pihak ketiga dianggap tidak tepercaya.
- Upload pertama hanya ke status privat/unlisted untuk pengujian yang disetujui; tidak ada publikasi publik tanpa approval.
- Semua keputusan, biaya, status job, approval, dan error penting harus masuk audit log platform.

## Gerbang POC

Paket tidak boleh diaktifkan untuk produksi sebelum:
1. versi dipatok dan build Docker berhasil;
2. health/API/adapter diuji;
3. jalur lokal menghasilkan MP4 nyata tanpa provider berbayar;
4. Master OFF terbukti memblokir job;
5. scheduler internal tidak dapat melewati scheduler Go;
6. approval publikasi diuji dari awal sampai akhir;
7. isolasi channel, secrets, log, dan artefak diuji;
8. hasil uji dan resource baseline dicatat di repository.


## Review dan publishing

Platform menyediakan:
- `GET /api/v1/jobs/{id}/content` untuk mengambil content bundle dari workspace channel.
- `POST /api/v1/jobs/{id}/approve` tetap tersedia sebagai override/review manual untuk exception yang sudah diperiksa operator.
- `POST /api/v1/jobs/{id}/publish` tetap memiliki pemeriksaan Master ON, review status platform, channel aktif, workspace sesuai, dan YouTube account terhubung.
- `GET/PUT /api/v1/channels/{id}/automation-policy` untuk mengatur enablement, auto research/generate/publish, batas upload harian, dan fact-check requirement per channel.

Catatan implementasi: policy kini sudah dipersistenkan, ditampilkan di dashboard, dan ditegakkan pada dispatch scheduler. Auto-publish end-to-end, autonomous topic discovery, serta feedback loop analytics belum selesai; `auto_publish` saat ini diteruskan sebagai metadata job dan belum boleh dianggap sebagai bukti upload otomatis aktif.

Upload menggunakan endpoint publish engine dengan `DEFAULT_PRIVACY_STATUS=private` yang dikunci pada Docker Compose. Tidak ada kontrol public publishing pada dashboard. Live upload masih harus diuji pada channel milik operator.
