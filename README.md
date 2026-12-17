# YouTube Short Agents

Platform **autonomous automation** untuk riset, produksi, optimasi, dan publikasi YouTube Shorts berbasis agen AI. Proyek dirancang **free-first**, modular, dapat dijalankan lokal melalui Docker, dan mendukung beberapa channel.

> **Status:** Tahap 3 — Go API sudah dapat mengirim job produksi ke engine POC dan menyinkronkan status job. Integration test PostgreSQL untuk gerbang Master OFF lulus di CI. Docker build dan smoke test container CI sudah lulus untuk health serta endpoint resume global. CI seluruh job lulus, termasuk build container dan verifikasi endpoint resume global serta per-workspace.

## Progress terbaru — 17 Desember 2026

**Koreksi arah produk — autonomous operation**

- [x] Requirement utama ditegaskan: sistem harus menjalankan siklus research → generate → quality/evidence gate → publish → analytics feedback secara otomatis, bukan berhenti pada dashboard/rekomendasi.
- [x] API policy otomatisasi per channel ditambahkan: enable/disable, auto research, auto generate, auto publish, privacy target, daily upload cap, kewajiban fact-check, dan consent eksplisit untuk aset AI-generated.
- [x] Default aman: policy belum aktif sampai di-enable; auto stages siap aktif, target publish `private`, batas 3 upload/hari, dan fact-check tetap wajib.
- [x] PostgreSQL migration serta GET/PUT `/api/v1/channels/{id}/automation-policy` ditambahkan.
- [x] Dashboard menyediakan kontrol policy per channel.
- [x] Scheduler hanya dispatch ketika policy channel aktif dan `auto_generate=true`; metadata research/publish, privacy, batas harian, dan fact-check diteruskan ke job.
- [x] Daily upload cap diperiksa sebelum dispatch job yang akan auto-publish.
- [x] Jadwal dapat dibuat tanpa topik manual ketika auto_research channel aktif; engine menjalankan research/plan dan memilih topik hasil riset.
- [x] Analytics collector berjalan otomatis tiap 6 jam (dapat dikonfigurasi), hanya untuk channel aktif dengan policy enabled dan Master ON; snapshot channel dan video disimpan ke PostgreSQL.
- [x] Engine menemukan hingga 5 upload terbaru dari uploads playlist setiap 6 jam dan menganalisis video baru maksimal sekali per 24 jam; collector memakai fallback learning refresh dengan backoff untuk laporan lama tanpa learning snapshot.
- [x] Strategy agent otomatis menerapkan learning high-confidence untuk format/length/hook/title dan alokasi content pillar yang selaras dengan primary KPI; kedua grup pembanding wajib memiliki minimal 4 video. auto_generate aktif menjadi izin autonomous learning.
- [x] Dashboard mendukung jadwal auto-topic dengan mengosongkan field topik.
- [x] Dashboard menampilkan status autonomous learning per video (pending/running/failed/completed), jumlah percobaan, waktu terakhir, dan error terakhir.
- [x] Privacy upload per channel mendukung `private`, `unlisted`, dan `public`; setting diteruskan ke workspace engine dan dipakai saat schedule/upload dibuat.
- [x] Workspace engine baru dikonfigurasi agar konten yang lolos quality/evidence gate dapat auto-approved; konten yang butuh fact-check tetap masuk review.
- [x] Endpoint policy menyinkronkan `approval_required` ke workspace engine yang sudah ada, sehingga channel lama tidak harus dibuat ulang untuk memakai autonomous approval.
- [x] CI baseline #50071185433 sebelumnya lulus seluruh job; validasi lanjutan setelah analytics learning, status dashboard, dan KPI-aligned pillar learning sedang berjalan.
- [x] Integration test untuk default policy, validasi privacy, dan penyimpanan policy ditambahkan; CI untuk commit ini belum dijalankan.
- [x] Worker autonomous publishing dipanggil setelah job selesai dan artefak tersinkron; hanya mempublikasikan bundle yang sudah `review_status=approved`, lolos evidence gate, channel aktif/terhubung, Master ON, dan daily cap belum tercapai.
- [x] Upload di-reserve sebelum side effect; hasil tidak pasti masuk `reconciliation_required` dan tidak di-retry otomatis untuk mencegah duplikasi.
- [x] Konten yang belum `ready`/approved, masih `simulated`, atau memiliki klaim yang butuh fact-check masuk `blocked_review`; placeholder MP4 tidak dapat lolos autonomous publisher.
- [ ] Retry/recovery aman untuk kegagalan sebelum side effect, audit trail terstruktur, dan rekonsiliasi otomatis masih belum selesai.
- [x] Media-rights provenance gate memvalidasi Pexels/Pixabay (HTTPS, external ID, creator, license) dan AI-generated (provider/model); AI media memerlukan consent awal per channel. Asset simulasi/tanpa provenance diblokir.
- [ ] Autonomous cadence yang mengatur jumlah produksi berdasarkan kapasitas channel, quota, dan hasil analytics belum selesai.
- [x] Go integration tests/`go vet`, dashboard build, Python compile, dan engine patch check lulus pada run #50075873371; engine runtime verification masih berjalan pada saat dokumentasi ini diperbarui.
- [ ] Engine runtime Docker build/health verification untuk patch terbaru masih berjalan; live OAuth dan upload sungguhan belum diverifikasi.
- [x] Adaptive cadence otomatis: membandingkan median performance score pada dua reporting window setara, minimal 3 video yang sama; mengubah interval +/-30 menit dalam rentang 2 jam–30 hari dan mencatat audit history. Dashboard menampilkan riwayat perubahan; Master OFF atau data tidak cukup tidak mengubah jadwal.
- [ ] Perluas learning ke pemilihan topik dan audience-demand signals setelah inventory video lengkap; live OAuth dan verifikasi upload nyata masih memerlukan kredensial operator.

Endpoint policy: `GET/PUT /api/v1/channels/{id}/automation-policy`.


**Tahap 6 — analytics video: persistensi awal dan API history**

- [x] Validasi envelope payload, array, item top performer, insight, batas ukuran, dan JSON malformed.
- [x] Kontrak payload diverifikasi terhadap source engine yang dipatok pada commit `33900b02ee17389d39e830b4906d90ca61c54fd8`: setiap top performer adalah performance report dengan `videoId`, `videoDetails`, `analytics`, `performance`, dan `analyzedAt`. Endpoint upstream saat ini hanya mengembalikan maksimal 5 report yang sudah dianalisis dalam 7 hari terakhir, bukan seluruh video channel.
- [x] Normalisasi field yang tersedia: video ID/title/published date, reporting period, views, impressions, CTR, watch time, average view duration/percentage, engagement, likes/comments, subscriber deltas, dan performance score.
- [x] Data simulasi serta report tanpa reporting window valid tidak disimpan sebagai bukti analytics.
- [x] Nilai metrik yang tidak tersedia tetap NULL; tidak diubah menjadi nol.
- [x] PostgreSQL `video_analytics_snapshots` dengan unique key channel + video + reporting window dan idempotent upsert.
- [x] Endpoint history channel-scoped dengan pagination (`limit`, `offset`) dan filter tanggal (`from`, `to`).
- [x] Integration test untuk normalisasi, menolak data simulasi, upsert idempotent, pagination/filter dasar, isolasi antar-channel, dan persistensi melalui endpoint fetch telah ditambahkan.
- [x] Cleanup fixture PostgreSQL pada test API lain diperbarui agar ikut mengosongkan tabel video snapshot yang memiliki foreign key ke channel.
- [ ] CI awal menemukan kegagalan fixture cleanup karena tabel video snapshot baru direferensikan oleh foreign key channel; seluruh test cleanup yang terpengaruh sudah diperbarui. Hasil CI ulang masih menunggu.
- [ ] UI tabel performa video, analisis strategi konten, rekomendasi otomatis, dan audit trail perubahan strategi belum dibuat.

Endpoint baru: `GET /api/v1/channels/{id}/analytics/videos/history?limit=30&offset=0&from=YYYY-MM-DD&to=YYYY-MM-DD`.

Dokumen desain dan batasan data: [Analytics Feedback Loop](docs/ANALYTICS_FEEDBACK_LOOP.md).

**Tahap berikutnya:**
1. Jalankan dan perbaiki seluruh Go test/CI termasuk PostgreSQL integration test.
2. Tambahkan API contract tests untuk reporting period, metrik NULL, dan pagination/date boundary.
3. Perluas engine agar menginventarisasi video terpublikasi dan menganalisisnya dalam batch terbatas; endpoint upstream saat ini hanya menyediakan maksimal lima report terbaru.
4. Bangun analysis service dengan perbandingan reporting window sebanding dan hasil `insufficient_data`.
5. Tambahkan bounded autonomous strategy feedback dan audit trail; manual review hanya untuk exception yang gagal quality/evidence gate.
6. Bangun dashboard tabel performa video dan panel review rekomendasi.
7. Verifikasi live menggunakan OAuth channel operator sebelum collection terjadwal diaktifkan.

## Tujuan

Membangun alur produksi konten YouTube Shorts orisinal dari riset sampai video siap ditinjau. Proyek ini bukan clipper dan tidak mengambil video pihak lain untuk diunggah ulang.

Prinsip:
- **Free-first:** utamakan komponen open-source dan layanan gratis.
- **Orchestrator sebagai pengendali:** Master Orchestrator mengatur agent, skill, jadwal, prioritas, kuota, dan pekerjaan.
- **Paket lengkap:** orchestrator terpilih diharapkan membawa agent/sub-agent, skills, tools, dan workflow.
- **Autonomous by policy:** research, generation, dan publishing dijalankan otomatis saat policy channel dan Master Orchestrator aktif; pemeriksaan fakta/kualitas tetap menjadi hard gate. Privasi publikasi default `private`, dan publikasi `public` harus diaktifkan secara eksplisit.
- **Tanpa biaya tersembunyi:** provider berbayar hanya boleh aktif dengan persetujuan dan batas penggunaan.
- **Konfigurabel:** channel, model, frekuensi, integrasi, dan kebijakan dapat diubah.

## Arsitektur Tahap 1

| Komponen | Teknologi | Tanggung jawab |
|---|---|---|
| Control plane/API | Go + net/http + pgx | Status, kontrol global, pencatatan job |
| AI execution plane | Python + FastAPI | Batas layanan untuk paket orchestrator/agent |
| Dashboard | React + TypeScript + Vite | Status, kontrol, pengajuan job |
| Database | PostgreSQL | Konfigurasi dan riwayat job |
| Message broker | Redis | Disiapkan untuk antrean tahap berikutnya |
| Runtime | Docker Compose | Menjalankan layanan lokal |

```text
Browser (React) -> Go Control API -> PostgreSQL
                         |          Redis (disiapkan)
                         v
                  Python Runtime API
                         |
                  Orchestrator package
                  + agents + skills
                         |
                  AI / media / YouTube adapters
```

**Pembagian Go dan Python:** Go menangani control plane yang stabil; Python menjadi runtime eksekusi AI karena ekosistem agent, model, riset, dan media yang luas. Dashboard hanya berkomunikasi dengan Go API.

## Hasil Tahap 2 — Audit Orchestrator

Audit kandidat open-source selesai. Paket yang dipilih untuk proof-of-concept pertama adalah [YouTube Automation Agent](https://github.com/darkzOGx/youtube-automation-agent), karena sudah membawa agent spesialis, Autonomous Channel Operator, scheduler, multi-channel workspace, API/MCP, dan approval sebelum publikasi.

- Lisensi MIT.
- Sumber dipatok pada commit `33900b02ee17389d39e830b4906d90ca61c54fd8`.
- Runtime paket adalah Node.js dan dijalankan terisolasi.
- Jalur gratis/lokal akan diuji dengan Ollama, TTS lokal, Chromium, dan FFmpeg.
- Paket belum disetujui untuk produksi.

Dokumentasi: [Laporan audit](docs/ORCHESTRATOR_AUDIT.md) · [Kontrak integrasi](docs/ORCHESTRATOR_INTEGRATION.md) · [POC Tahap 3](docs/STAGE3_POC.md).

## POC Tahap 3 — status

- [x] Source inspection pada commit upstream yang dipatok.
- [x] Temukan risiko: scheduler upstream default aktif saat runtime workspace siap.
- [x] Siapkan patch build-time yang menonaktifkan scheduler internal dan menolak resume melalui endpoint global maupun per-workspace.
- [x] Siapkan Dockerfile terisolasi dan profile opsional `agent-poc` tanpa port host.
- [x] Build dan smoke test image Docker di CI; uji Docker lokal pada mesin pengembang masih diperlukan.
- [x] Implementasikan Go adapter untuk submit produksi melalui API engine dengan API key.
- [x] Implementasikan sinkronisasi status engine saat `GET /api/v1/jobs/{id}` dipanggil.
- [x] Implementasikan kontrol resume/cancel job melalui Go API dengan gerbang Master ON untuk resume.
- [x] Implementasikan worker polling status engine (default 15 detik, dapat dikonfigurasi).
- [x] Implementasikan sinkronisasi artefak MP4 ke volume persisten platform dan endpoint unduh.
- [x] Integration test PostgreSQL membuktikan Master OFF memblokir dispatch dan resume; cancel tetap tersedia sebagai emergency stop.
- [x] CI build Docker, memeriksa health, dan memverifikasi endpoint resume scheduler global ditolak HTTP 403.
- [x] CI membangun container dan memverifikasi endpoint resume scheduler global serta per-workspace ditolak HTTP 403.
- [x] Dashboard menampilkan detail job, progress/stage engine, error sinkronisasi, dan tombol unduh MP4 saat artefak tersedia.
- [ ] Produksi MP4 lokal tanpa provider berbayar.
- [x] Integration test approval manusia dan upload privat melalui engine stub.
- [x] Integration test routing job ke workspace channel dan validasi channel aktif.
- [ ] Uji live OAuth/upload privat pada akun YouTube operator, produksi MP4 nyata, dan resource baseline.

Detail dan runbook: [docs/STAGE3_POC.md](docs/STAGE3_POC.md).

## Manajemen channel — fondasi awal

- [x] API registry channel: daftar, buat, dan perbarui channel.
- [x] Metadata dasar: nama, YouTube Channel ID, niche, bahasa, zona waktu, dan status draft/active/paused/archived.
- [x] PostgreSQL migration dan integration test CRUD di CI.
- [x] Dashboard channel management: registrasi, daftar, aktivasi, dan pause.
- [x] Dashboard schedule per channel: buat, pause/aktifkan, hapus, dan pantau waktu eksekusi berikutnya.
- [x] Provisioning workspace engine terisolasi per channel; credential store terpisah, policy otomatisasi dikendalikan platform, scheduler internal tetap pause.
- [x] Job produksi memilih channel aktif dan semua operasi submit/status/resume/cancel/unduh diarahkan ke workspace channel tersebut.
- [x] Endpoint provisioning ulang untuk channel yang dibuat sebelum engine tersedia.
- [x] Google OAuth authorization-code flow per channel dengan state sekali pakai dan masa berlaku 10 menit.
- [x] Scope `youtube.upload`, `youtube.readonly`, dan `yt-analytics.readonly`; verifikasi channel melalui YouTube Data API.
- [x] Endpoint analytics per channel melalui workspace engine terisolasi dan tombol load/refresh di dashboard.
- [x] Snapshot metrik channel dinormalisasi dan disimpan ke PostgreSQL; tersedia endpoint riwayat hingga 90 snapshot.
- [x] Dashboard menampilkan KPI channel dan perubahan antar-snapshot, plus grafik tren total views, subscribers, dan views 28 hari.
- [x] Client secret dan refresh token disimpan pada credential/token store workspace terisolasi, bukan di database platform.
- [ ] Uji live OAuth dan pembacaan analytics dengan Google Cloud Client ID milik operator.
- [x] API ide per channel: daftar, simpan, dan perbarui ide pada workspace engine masing-masing.
- [x] Generate job produksi dari ide melalui Go Control Plane; Master OFF memblokir generate.
- [x] Strategi channel draft diteruskan ke tahap strategy pipeline saat generate dari ide.
- [x] Research stage mengambil sinyal tren YouTube dan channel kompetitor yang dikonfigurasi; source catalog diteruskan ke strategy stage.
- [x] Jika sinyal live tidak tersedia, pipeline melanjutkan dengan strategi channel dan fallback evergreen tanpa mengarang sumber.
- [x] Produksi dipatok ke format Shorts 1–3 menit; API menolak durasi long-form.
- [x] Dashboard backlog ide per channel dengan edit topik dan panjang produksi terkunci pada Shorts 1–3 menit.
- [x] API dan dashboard konfigurasi strategi channel (objective, audience, content pillars, cadence, format, KPI) disimpan sebagai draft.
- [x] Autonomous operator start tidak diekspos; dispatch otomatis tetap melalui Go Master Orchestrator.

## Scheduler platform — tahap awal

- [x] Tabel jadwal persisten per channel.
- [x] Worker Go membaca jadwal jatuh tempo dengan PostgreSQL row locking.
- [x] Master Orchestrator OFF mencegah dispatch jadwal.
- [x] Interval produksi minimum 2 jam, dapat dikonfigurasi per jadwal.
- [x] Dashboard untuk membuat, pause/aktifkan, dan menghapus jadwal.
- [ ] Redis-backed durable queue, retry, idempotency, dead-letter, dan observability.

## Keamanan API — fondasi autentikasi

- [x] Bearer token wajib untuk seluruh endpoint API selain health check.
- [x] API menolak semua akses API jika token server belum dikonfigurasi.
- [x] Dashboard menyediakan sesi token dan tombol keluar.
- [x] Unit test middleware autentikasi.
- [ ] Role/permission scope, audit log, rate limiting, dan TLS untuk deployment publik.

## Setup YouTube OAuth

1. Aktifkan **YouTube Data API v3** dan **YouTube Analytics API** pada project Google Cloud.
2. Konfigurasikan OAuth consent screen dan buat OAuth Client ID bertipe **Web application**.
3. Tambahkan authorized redirect URI yang persis sama dengan `GOOGLE_OAUTH_REDIRECT_URL`:
   `http://localhost:3000/api/v1/oauth/google/callback`
4. Isi `GOOGLE_OAUTH_CLIENT_ID` dan `GOOGLE_OAUTH_CLIENT_SECRET` pada file `.env`.
5. Pastikan engine POC aktif dan channel sudah memiliki status engine workspace `ready`. Setiap workspace baru otomatis diberi konfigurasi provider Ollama lokal (`LOCAL_AI_BASE_URL` dan `LOCAL_AI_MODEL`) karena workspace terisolasi tidak memakai fallback credential environment global. Jika TTS lokal tersedia, isi `KOKORO_TTS_URL` atau `LOCAL_TTS_URL` beserta `LOCAL_TTS_VOICE`/`LOCAL_TTS_MODEL`; pengaturan ini juga disalin ke credential workspace. Jangan gunakan `localhost` untuk TTS yang berjalan di container lain—gunakan nama service Docker atau alamat host yang dapat dijangkau container. Tanpa endpoint TTS, renderer dapat menghasilkan MP4 tanpa narasi suara.
6. Buka dashboard, pilih **Connect YouTube** pada channel yang ingin dihubungkan, lalu selesaikan consent Google.

Jika akun Google mengelola beberapa channel YouTube, isi YouTube Channel ID target pada registrasi channel sebelum menekan Connect YouTube agar akun yang benar dapat dipilih. OAuth meminta scope upload, read-only channel, dan read-only YouTube Analytics. State callback bersifat sekali pakai dan kedaluwarsa dalam 10 menit. Access/refresh token dikirim langsung ke endpoint internal engine dan disimpan pada token store workspace channel dengan permission file owner-only; token tidak disimpan dalam tabel platform. Untuk VPS, ubah redirect URI ke alamat HTTPS publik yang persis didaftarkan pada Google Cloud.

## Yang tersedia pada Tahap 1

- [x] Struktur monorepo.
- [x] Go API: health check, status sistem, kontrol Master Orchestrator, dan endpoint job.
- [x] Penyimpanan konfigurasi dan job pada PostgreSQL.
- [x] Python runtime boundary.
- [x] Dashboard React awal.
- [x] Docker Compose: API, dashboard, Python, PostgreSQL, Redis.
- [ ] Smoke test pada mesin pengembang.

## Menjalankan di Windows (PowerShell)

Prasyarat: Git dan Docker Desktop dengan Docker Compose.

```powershell
git clone https://github.com/ilhamafandi21/youtube-short-agents.git
cd youtube-short-agents
Copy-Item .env.example .env
docker compose up --build -d
docker compose ps
```

Buka dashboard di http://localhost:3000 dan Go API di http://localhost:8080.

Untuk menjalankan engine POC dengan model teks lokal, isi `YOUTUBE_AGENT_API_KEY` di `.env`, lalu jalankan:
```powershell
docker compose --profile agent-poc build youtube-agent
docker compose --profile agent-poc up -d ollama
docker compose --profile agent-poc exec ollama ollama pull qwen3:4b
docker compose --profile agent-poc up -d youtube-agent
docker compose --profile agent-poc ps
```
Model disimpan pada volume Docker `ollama_models` dan tidak perlu diunduh ulang setiap restart. Ollama maupun engine tidak dipublikasikan ke port host. Default ini memakai model teks lokal Qwen3 4B dan renderer slideshow FFmpeg; narasi suara lokal memerlukan server Kokoro/Piper terpisah yang dapat dijangkau container. Jangan mengisi credential cloud jika ingin menghindari biaya. Scheduler internal upstream dipaksa nonaktif oleh patch build-time; semua kontrol otomatis harus melalui Go Master Orchestrator. Lihat [runbook POC](docs/STAGE3_POC.md).

### Runtime AI dan TTS lokal

Profile `agent-poc` menyediakan:
- Ollama untuk text generation lokal (model default `qwen3:4b`).
- Kokoro FastAPI CPU `v0.10.0` untuk narasi lokal OpenAI-compatible; hanya jaringan internal Docker, tanpa port host.
- Engine memakai `TTS_PROVIDER=local`, voice `af_heart`, model `kokoro`.

Jalankan setelah menyalin `.env.example` menjadi `.env` dan mengisi API token:
```powershell
docker compose --profile agent-poc up -d ollama kokoro
docker compose --profile agent-poc exec ollama ollama pull qwen3:4b
docker compose --profile agent-poc build youtube-agent
docker compose --profile agent-poc up -d youtube-agent
docker compose --profile agent-poc ps
```

Kokoro CPU dapat membutuhkan RAM dan waktu inisialisasi yang cukup besar. Build/start service bukan bukti audio berhasil dihasilkan; verifikasi narasi WAV/MP3 dan MP4 hasil pipeline masih menjadi pengujian runtime wajib. Untuk mesin dengan GPU NVIDIA, konfigurasi image GPU Kokoro perlu dipilih dan diuji secara terpisah.

## Keamanan dan biaya

Jangan commit `.env`, API key, token, OAuth secret, atau kredensial channel. Provider cloud/paid tidak dikonfigurasi di profile POC. Default video provider adalah slideshow lokal. Engine hanya berada pada jaringan internal Docker dan API key wajib disetel saat menjalankan profile POC.

Go API mewajibkan Bearer token pada seluruh endpoint `/api/*`; hanya `/healthz` yang dikecualikan. Middleware gagal-tertutup jika `API_AUTH_TOKEN` kosong. Dashboard meminta token dan menyimpannya di `sessionStorage` untuk sesi tab browser.

Buat token sebelum menjalankan stack (PowerShell):
```powershell
$token = [Convert]::ToBase64String((1..48 | ForEach-Object { Get-Random -Maximum 256 }))
(Get-Content .env) -replace '^API_AUTH_TOKEN=.*

## Roadmap

1. **Tahap 1 — Fondasi:** selesai dibuat; perlu smoke test lokal.
2. **Tahap 2 — Audit orchestrator:** selesai.
3. **Tahap 3 — POC integrasi:** image engine dipatok dan scheduler dipaksa mulai pause; adapter submit Go, sinkronisasi status, dan pengujian gerbang Master OFF sudah dibuat; uji Docker, artefak MP4 nyata, dan render lokal masih berjalan.
4. **Tahap 4 — Pipeline konten:** riset, strategi, script, visual, audio, FFmpeg, quality checks, asset storage.
5. **Tahap 5 — YouTube:** OAuth per channel dan jalur approval → upload privat sudah diimplementasikan; live OAuth/upload dengan akun operator dan penjadwalan publik masih perlu diverifikasi.
6. **Tahap 6 — Analytics:** evaluasi performa, eksperimen, dan optimasi strategi.

Detail teknis: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) dan [docs/ROADMAP.md](docs/ROADMAP.md).

## Lisensi

MIT. Lihat [LICENSE](LICENSE).
, "API_AUTH_TOKEN=$token" | Set-Content .env
```

Jangan expose API ke internet sebelum TLS, rate limiting, role/permission scope, audit log, secret management, dan hardening deployment VPS disiapkan.

## Roadmap

1. **Tahap 1 — Fondasi:** selesai dibuat; perlu smoke test lokal.
2. **Tahap 2 — Audit orchestrator:** selesai.
3. **Tahap 3 — POC integrasi:** image engine dipatok dan scheduler dipaksa mulai pause; adapter submit Go, sinkronisasi status, dan pengujian gerbang Master OFF sudah dibuat; uji Docker, artefak MP4 nyata, dan render lokal masih berjalan.
4. **Tahap 4 — Pipeline konten:** riset, strategi, script, visual, audio, FFmpeg, quality checks, asset storage.
5. **Tahap 5 — YouTube:** multi-channel, OAuth, upload privat, approval, dan jadwal publikasi berbasis data.
6. **Tahap 6 — Analytics:** evaluasi performa, eksperimen, dan optimasi strategi.

Detail teknis: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) dan [docs/ROADMAP.md](docs/ROADMAP.md).

## Lisensi

MIT. Lihat [LICENSE](LICENSE).


## Validasi riset sumber

Research source catalog divalidasi sebelum diteruskan ke penulis naskah. Hanya URL HTTPS publik yang diterima; localhost, alamat IP privat, host internal, URL malformed, entri tanpa judul/publisher, dan duplikasi ditolak. Klaim AI hanya dapat merujuk URL yang ada pada katalog sumber tervalidasi. Jika riset live tidak tersedia, pipeline menggunakan fallback strategi tanpa mengarang sumber.


Naskah yang belum memiliki klaim terstruktur atau memiliki klaim tanpa sumber tervalidasi otomatis ditahan pada status `blocked_review`; jalur normal tidak memerlukan persetujuan per video, tetapi konten yang gagal evidence gate tidak boleh dipaksa publish. Automated media-rights verifier masih menjadi pekerjaan tersisa.

CI engine runtime juga membuat dan memeriksa MP4 vertikal dengan audio track menggunakan FFmpeg/ffprobe di dalam image engine. Ini memvalidasi toolchain media, bukan bukti bahwa seluruh pipeline AI telah menghasilkan video end-to-end.


**Format Shorts:** slideshow dan hybrid render dinormalisasi ke kanvas vertikal 1080×1920 (9:16). Thumbnail tetap memakai format landscape terpisah. CI memeriksa toolchain FFmpeg dengan sampel vertikal; pipeline AI penuh tetap perlu uji runtime.

Analytics dashboard juga menyediakan pengambilan data performa video per channel melalui endpoint analytics workspace, terpisah dari snapshot metrik channel. Cakupan video-level bergantung pada data yang dikembalikan agent dan izin YouTube API.