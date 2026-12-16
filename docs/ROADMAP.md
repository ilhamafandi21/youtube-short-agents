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
- [ ] Buktikan integrasi teknis melalui POC terisolasi pada Tahap 3.

**Kandidat POC:** [darkzOGx/youtube-automation-agent](https://github.com/darkzOGx/youtube-automation-agent), MIT, dipatok ke commit `33900b02ee17389d39e830b4906d90ca61c54fd8`. Audit: [ORCHESTRATOR_AUDIT.md](ORCHESTRATOR_AUDIT.md).

## Tahap 3 — POC integrasi dan orchestration
- [ ] Jalankan paket agent sebagai layanan Node.js terisolasi pada commit yang dipatok.
- [ ] Implementasikan adapter HTTP internal dari Go Control Plane.
- [ ] Buktikan Master OFF memblokir seluruh dispatch.
- [ ] Buktikan scheduler internal paket tidak melewati scheduler/policy Go.
- [ ] Uji produksi MP4 lokal tanpa provider berbayar.
- [ ] Uji approval, resume, status job, secrets, dan isolasi channel.
- [ ] Catat resource baseline CPU/RAM/VRAM/disk dan hasil tes.

- [ ] Redis queue dan worker consumer.
- [ ] Status job queued, running, waiting_approval, succeeded, failed, cancelled.
- [ ] Retry, timeout, idempotency, dead-letter handling.
- [ ] Scheduler berbasis waktu, event, kondisi, prioritas, kuota, dan stok.
- [ ] Interval minimum produksi awal 2 jam, dapat dikonfigurasi.
- [ ] Log, metrics, audit trail, notifikasi.

## Tahap 4 — Pipeline konten orisinal
- [ ] Riset dan validasi sumber.
- [ ] Strategi channel, ide, naskah, storyboard.
- [ ] Visual/audio melalui adapter.
- [ ] Rendering FFmpeg, quality checks, asset library.

## Tahap 5 — YouTube
- [ ] Multi-channel dan OAuth dengan scope minimal.
- [ ] Upload privat untuk pengujian.
- [ ] Approval manusia sebelum publikasi.
- [ ] Penjadwalan berdasarkan data audiens/channel.

## Tahap 6 — Analytics
- [ ] Metrik channel/video.
- [ ] Eksperimen jadwal dan format.
- [ ] Umpan balik performa ke strategi dan scheduler.
