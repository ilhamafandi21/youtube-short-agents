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
- [ ] Inventaris kandidat open-source yang siap digunakan.
- [ ] Audit lisensi, aktivitas, dokumentasi, tests, dan security advisories.
- [ ] Pastikan paket membawa agent/sub-agent, skills, tools, dan workflow.
- [ ] Bandingkan kebutuhan RAM/CPU/VRAM dan provider gratis/lokal.
- [ ] Pilih paket dan dokumentasikan alasannya.
- [ ] Integrasikan melalui adapter Python.

## Tahap 3 — Orchestration dan scheduler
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
