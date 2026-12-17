# Roadmap Pengembangan

## Tahap 1 — Fondasi platform
- [x] Monorepo Go, Python, React.
- [x] Go API dan PostgreSQL.
- [x] Kontrol ON/OFF Master Orchestrator.
- [x] Pencatatan job dan dashboard awal.
- [x] Python execution boundary.
- [x] Docker Compose.
- [ ] Smoke test lokal.

## Tahap 2 — Audit paket orchestrator
- [x] Inventaris kandidat open-source yang relevan.
- [x] Audit lisensi, aktivitas repository, dokumentasi, tests, CI, dan risiko pemeliharaan.
- [x] Verifikasi ketersediaan agent spesialis, skill, tools, workflow, API, dan approval.
- [x] Audit jalur provider lokal/gratis dan identifikasi kebutuhan resource yang harus diukur saat POC.
- [x] Pilih kandidat utama dan dokumentasikan alasan serta batasannya.
- [x] Tetapkan kontrak integrasi dan gerbang keamanan.
- [x] POC teknis dipersiapkan dengan source pin dan patch scheduler-start-paused.

**Kandidat POC:** [darkzOGx/youtube-automation-agent](https://github.com/darkzOGx/youtube-automation-agent), MIT, dipatok ke commit `33900b02ee17389d39e830b4906d90ca61c54fd8`. Audit: [ORCHESTRATOR_AUDIT.md](ORCHESTRATOR_AUDIT.md).

## Tahap 3 — POC integrasi dan orchestration
- [x] Source inspection pada commit upstream yang dipatok.
- [x] Temukan risiko scheduler upstream yang default aktif setelah workspace siap.
- [x] Tambahkan patch startup agar scheduler internal mulai pause.
- [x] Tambahkan Dockerfile upstream pinned dan profile Compose opsional tanpa port host.
- [ ] Build dan jalankan image POC pada Docker lokal.
- [x] Implementasikan adapter HTTP internal untuk submit job produksi dari Go Control Plane.
- [x] Implementasikan sinkronisasi status engine on-demand melalui endpoint detail job.
- [x] Polling background status engine melalui worker Go.
- [x] Sinkronisasi artefak MP4 ke volume persisten platform dan endpoint unduh.
- [x] Endpoint resume/cancel melalui Go adapter; resume tunduk pada Master Orchestrator ON.
- [x] Integration test PostgreSQL membuktikan Master OFF memblokir dispatch dan resume; cancel tetap diizinkan sebagai emergency stop.
- [x] Tambahkan build-time patch yang mematikan scheduler internal dan menolak resume melalui endpoint global maupun workspace.
- [x] CI membangun image Docker, memeriksa health, dan membuktikan endpoint resume global ditolak HTTP 403 pada container nyata.
- [x] Verifikasi endpoint resume global dan per-workspace pada container nyata di CI; keduanya menolak resume dengan HTTP 403.
- [ ] Jalankan dan verifikasi Docker Compose pada mesin pengembang.
- [x] Tambahkan service Ollama internal, volume model persisten, dan konfigurasi Qwen3 4B untuk text generation lokal.
- [x] CI memverifikasi FFmpeg runtime menghasilkan MP4 vertikal valid dengan audio track.
- [ ] Uji pipeline aplikasi end-to-end dengan model lokal, narasi Kokoro nyata, visual final, dan MP4 produksi.
- [ ] Uji approval, resume, status job, secrets, dan isolasi channel.
- [ ] Catat resource baseline CPU/RAM/VRAM/disk dan hasil tes.

## Tahap 3B — Queue dan scheduler platform
- [ ] Redis queue dan worker consumer.
- [ ] Status job queued, running, waiting_approval, succeeded, failed, cancelled.
- [ ] Retry, timeout, idempotency, dead-letter handling.
- [x] Scheduler berbasis interval waktu per channel; event, kondisi, prioritas, kuota, dan stok masih direncanakan.
- [x] Interval minimum produksi 2 jam, dapat dikonfigurasi per jadwal.
- [ ] Log terstruktur, metrics, audit trail, dan notifikasi.

- [x] Dashboard jadwal per channel: create, pause/aktifkan, delete, dan next-run display.
- [x] Integration test PostgreSQL untuk CRUD jadwal dan batas interval.
- [x] Integration test worker: Master OFF memblokir dispatch; Master ON mengirim job satu kali ke workspace channel.
- [x] Jadwal channel nonaktif ditunda dan tidak mengubah waktu eksekusi terakhir.

## Tahap 3C — Channel registry
- [x] Tabel channel dengan metadata nama, YouTube Channel ID, niche, bahasa, zona waktu, dan status.
- [x] API daftar, buat, dan perbarui channel.
- [x] Integration test CRUD PostgreSQL di CI.
- [x] UI dashboard untuk mengelola channel: registrasi, daftar, aktivasi, dan pause.
- [x] Provisioning workspace engine terisolasi per channel dengan credential store terpisah dan scheduler tetap pause.
- [x] Job produksi diarahkan ke workspace channel yang dipilih pada submit, polling, resume, cancel, dan pengambilan artefak.
- [x] Provisioning ulang untuk channel yang dibuat saat engine belum aktif.
- [x] OAuth authorization-code flow per channel dengan state sekali pakai dan scope upload/read-only.
- [x] Penyimpanan credential client dan refresh token pada workspace engine yang terisolasi.
- [ ] Live OAuth dan pembacaan analytics verification dengan Google Cloud credentials operator.

## Tahap 3D — Keamanan API
- [x] Bearer token middleware untuk seluruh endpoint API selain health check.
- [x] Fail-closed jika API_AUTH_TOKEN belum disetel.
- [x] Form token sesi browser pada dashboard.
- [x] Unit test autentikasi.
- [ ] Role-based access control, audit log, rate limiting, dan TLS deployment.

## Tahap 3E — Autonomous channel policy
- [x] Persistensi policy otomatisasi per channel.
- [x] API GET/PUT policy: enabled, auto research, auto generate, auto publish, privacy target, daily upload cap, require fact-check, dan consent aset AI-generated.
- [x] Default fail-closed: policy disabled sampai diaktifkan; target publikasi private; batas upload harian; fact-check wajib.
- [x] Integration test default policy, validasi privacy, dan penyimpanan policy ditambahkan.
- [x] Dashboard untuk mengatur policy per channel.
- [x] Dashboard menampilkan audit history adaptive cadence per channel.
- [x] Sinkronisasi `approval_required` dan `default_privacy_status` ke workspace engine existing saat policy disimpan.
- [x] Publishing schedule memakai privacy channel (`private`, `unlisted`, `public`) saat upload YouTube.
- [ ] Dashboard untuk memantau autonomous runs, blocked review, publishing, dan reconciliation.
- [x] Enforcement policy pada scheduler dispatch: channel policy aktif dan auto_generate wajib; policy, publish mode, daily cap, dan fact-check flag diteruskan ke job.
- [x] Autonomous publisher worker untuk konten engine-approved dengan evidence gate, channel/master guard, daily cap, channel-configured privacy (`private`/`unlisted`/`public`), dan idempotent upload reservation.
- [x] Job yang belum lolos review diblokir; hasil upload tidak pasti masuk reconciliation_required tanpa retry berisiko duplikasi.
- [x] Publisher fail-closed untuk production status selain `ready` dan menolak asset bundle yang ditandai `simulated`.
- [x] Schedule tanpa topik manual ketika auto_research aktif; engine menjalankan research/plan dan memilih topik dari hasil riset.
- [x] Analytics collector background dengan interval default 6 jam, menghormati Master ON dan channel automation policy, menyimpan snapshot channel/video.
- [x] Adaptive cadence berdasarkan dua reporting window setara, minimal tiga video yang sama, median performance score, perubahan interval +/-30 menit, batas 120–43200 menit, dan audit trail idempotent.
- [x] Analytics collector memicu recent-upload discovery (hingga 5 video per siklus, cache 6 jam), learning refresh per video dengan retry/backoff dan idempotency per reporting window.
- [x] Strategy agent auto-approve learning high-confidence untuk format/length/hook/title dan alokasi pillar yang selaras dengan primary KPI (minimal 4 video per grup) ke future content plans saat auto_generate aktif.
- [ ] Perluas feedback ke pemilihan topik dan audience-demand signals setelah inventory video lengkap; quota-aware adaptive scheduling masih perlu integrasi kuota API.
- [x] Automated media-rights verifier: provenance stock Pexels/Pixabay (HTTPS, ID, creator, license) dan AI-generated (provider/model + consent channel); simulasi/tanpa provenance diblokir.
- [x] CI run #50075873371: Go tests/vet, dashboard build, Python compile, dan engine patch check lulus; engine Docker runtime verification masih berjalan.
- [x] Retry/backoff dan idempotency per video/reporting window pada analytics learning refresh.
- [ ] Retry/backoff end-to-end untuk dispatch/publishing, quota enforcement API, audit log operasional, dan alerting.

## Tahap 4 — Pipeline konten orisinal
- [x] Backlog ide per channel melalui workspace engine dan dashboard platform.
- [x] Generate job produksi dari ide dengan gerbang Master Orchestrator.
- [x] Strategy context channel (objective, audience, value proposition, constraints, content pillar) diteruskan ke pipeline saat generate dari ide.
- [x] Research stage memanggil trend/competitor research agent dan meneruskan source catalog ke strategy stage.
- [x] Research fallback menjaga pipeline tetap berjalan tanpa mengarang URL/sumber ketika sinyal live tidak tersedia.
- [x] Validasi source catalog: HTTPS saja, blokir localhost/private IP/internal host, wajibkan title dan publisher, deduplikasi URL, batasi jumlah sumber, dan buang tanggal invalid.
- [x] CI menguji validator sumber dan Docker engine membawa validator ke runtime.
- [x] Naskah menyimpan katalog bukti riset dan menghitung klaim yang tidak punya sumber tervalidasi.
- [x] Naskah tanpa klaim terstruktur atau klaim tanpa sumber dipaksa masuk `blocked_review` meskipun auto-approval disetel; tidak ada auto-publish untuk evidence yang belum lengkap.
- [x] API, scheduler, dan pipeline engine menggunakan durasi Shorts 1–3 menit.
- [x] Konfigurasi strategi per channel melalui API/dashboard; hanya disimpan sebagai draft, tidak menyalakan autonomous operator.
- [ ] Riset dan validasi sumber.
- [x] Konfigurasi strategi channel dan backlog ide; naskah/storyboard otomatis masih perlu verifikasi end-to-end.
- [ ] Visual/audio melalui adapter.
- [x] Service Kokoro FastAPI CPU v0.10.0 ditambahkan ke profile agent-poc, internal-only, terhubung ke engine melalui OpenAI-compatible API.
- [ ] Verifikasi runtime audio narasi Kokoro dan MP4 hasil pipeline pada Docker.
- [x] Output slideshow dan hybrid dinormalisasi ke resolusi vertikal 1080x1920 (9:16); metadata produksi mengikuti resolusi aktual target.
- [ ] Rendering FFmpeg end-to-end dari visual/narasi nyata, quality checks menyeluruh, dan asset library.

## Tahap 5 — YouTube
- [x] Multi-channel registry dengan workspace engine dan credential terisolasi per channel.
- [x] OAuth per channel dengan scope upload/read-only dan penyimpanan refresh token per workspace.
- [x] Manual review/approval API tetap tersedia untuk exception; jalur normal dapat auto-approve oleh engine hanya jika quality/evidence gate lulus.
- [x] Upload manual via engine publish endpoint; privacy dipaksa `private`.
- [x] Upload baru diblokir ketika Master Orchestrator OFF.
- [x] Reservasi upload dan state rekonsiliasi mencegah retry yang berpotensi menggandakan video.
- [ ] Live OAuth dan upload privat dengan akun channel uji.
- [ ] Penjadwalan berdasarkan data audiens/channel.

## Tahap 6 — Analytics
- [x] Adapter API analytics read-only per channel melalui workspace engine.
- [x] Dashboard untuk memuat dan me-refresh snapshot analytics channel.
- [x] Normalisasi snapshot metrik channel dan penyimpanan riwayat di PostgreSQL.
- [x] KPI ringkas per channel (total views, subscribers, jumlah video, views 28 hari) dengan perubahan terhadap snapshot sebelumnya.
- [x] Grafik time series untuk total views, subscribers, dan views 28 hari berdasarkan riwayat snapshot tersimpan.
- [x] Endpoint analytics performa video per channel melalui workspace terisolasi; dashboard menampilkan payload top performers dan insights.
- [x] Validasi payload video dan item top performer sesuai kontrak engine pinned.
- [x] Normalisasi performance report video berdasarkan field engine yang terverifikasi.
- [x] Exclude simulated report dan report tanpa reporting period valid dari evidence storage.
- [x] PostgreSQL snapshot per video dengan nullable metrics, raw report JSONB, dan idempotent upsert berdasarkan channel/video/reporting window.
- [x] Endpoint history per channel dengan pagination dan filter tanggal.
- [x] Integration test ditambahkan untuk normalisasi, simulasi, upsert idempotent, dan channel isolation; hasil CI masih menunggu verifikasi.
- [ ] API contract tests tambahan untuk batas tanggal, metrik NULL, dan pagination.
- [x] Analysis service awal untuk adaptive cadence memakai reporting window sebanding, minimal 3 video overlap, median robust, dan no-op saat insufficient_data.
- [ ] Analysis service lanjutan untuk rekomendasi topik, hook, durasi, format, dan strategi konten.
- [ ] Autonomous strategy feedback dengan batas perubahan yang dapat dikonfigurasi dan audit trail; human approval hanya untuk exception/policy changes.
- [ ] UI tabel performa video dan panel review rekomendasi menggantikan JSON mentah.
- [ ] KPI agregat lintas channel, metrik retention/CTR per video (hanya jika tersedia dari API), eksperimen jadwal dan format.
- [ ] Umpan balik performa ke strategi dan scheduler secara otomatis, dengan guardrail minimum sample dan quality/evidence gate.
