# YouTube Short Agents

Platform otomasi produksi YouTube Shorts berbasis agen AI. Proyek dirancang **free-first**, modular, dapat dijalankan lokal melalui Docker, dan nantinya mendukung beberapa channel serta beberapa paket orchestrator.

> **Status:** Tahap 2 — audit paket selesai. Kandidat utama untuk proof-of-concept telah dipilih; belum diintegrasikan atau diaktifkan untuk produksi.

## Tujuan

Membangun alur produksi konten YouTube Shorts orisinal dari riset sampai video siap ditinjau. Proyek ini bukan clipper dan tidak mengambil video pihak lain untuk diunggah ulang.

Prinsip:
- **Free-first:** utamakan komponen open-source dan layanan gratis.
- **Orchestrator sebagai pengendali:** Master Orchestrator mengatur agent, skill, jadwal, prioritas, kuota, dan pekerjaan.
- **Paket lengkap:** orchestrator terpilih diharapkan membawa agent/sub-agent, skills, tools, dan workflow.
- **Human approval:** publikasi publik wajib melewati persetujuan manusia.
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

Audit kandidat open-source selesai. Paket yang dipilih untuk proof-of-concept pertama adalah [YouTube Automation Agent](https://github.com/darkzOGx/youtube-automation-agent), karena sudah membawa agent spesialis (strategy, script, thumbnail, SEO, production, publishing, analytics), Autonomous Channel Operator, scheduler, multi-channel workspace, API/MCP, dan approval sebelum publikasi.

- Lisensi MIT.
- Sumber dipatok pada commit `33900b02ee17389d39e830b4906d90ca61c54fd8` untuk tahap pengujian; bukan mengambil branch `master` yang bergerak.
- Runtime paket adalah Node.js dan akan dijalankan terisolasi. Go tetap menjadi Master Control Plane; React tetap dashboard utama; Python tetap batas adapter AI/media.
- Jalur gratis/lokal akan diuji dengan Ollama, Kokoro lokal, Chromium, dan FFmpeg. Provider berbayar tidak dikonfigurasi.
- Paket belum diimpor atau dijalankan. Master OFF, scheduler, approval, API, biaya, dan isolasi channel harus lulus POC sebelum produksi.

Dokumentasi: [Laporan audit](docs/ORCHESTRATOR_AUDIT.md) · [Kontrak integrasi](docs/ORCHESTRATOR_INTEGRATION.md).

## Yang tersedia pada Tahap 1

- [x] Struktur monorepo.
- [x] Go API: health check, status sistem, kontrol Master Orchestrator, dan endpoint job.
- [x] Penyimpanan konfigurasi dan job pada PostgreSQL.
- [x] Python runtime boundary.
- [x] Dashboard React awal.
- [x] Docker Compose: API, dashboard, Python, PostgreSQL, Redis.
- [x] Dokumentasi arsitektur dan roadmap.
- [ ] Smoke test pada mesin pengembang.

## Menjalankan di Windows (PowerShell)

Prasyarat: Git dan Docker Desktop dengan Docker Compose. Toolchain Go, Python, Node.js, PostgreSQL, dan Redis tidak perlu dipasang global jika memakai Docker.

```powershell
git clone https://github.com/ilhamafandi21/youtube-short-agents.git
cd youtube-short-agents
Copy-Item .env.example .env
docker compose up --build -d
docker compose ps
```

Buka:
- Dashboard: http://localhost:3000
- Go API: http://localhost:8080
- API health: http://localhost:8080/healthz
- Python health: http://localhost:8001/healthz
- Python runtime: http://localhost:8001/v1/runtime

Log dan penghentian:

```powershell
docker compose logs -f
docker compose down
```

Database disimpan di volume `postgres_data`. Untuk menghapus seluruh data lokal juga:

```powershell
docker compose down -v
```

**Perhatian:** `down -v` menghapus data PostgreSQL proyek.

## API Tahap 1

| Method | Endpoint | Fungsi |
|---|---|---|
| GET | `/healthz` | Health check |
| GET | `/api/v1/system/status` | Status layanan |
| GET | `/api/v1/orchestrator` | Status Master Orchestrator |
| PUT | `/api/v1/orchestrator` | Mengubah status ON/OFF |
| GET | `/api/v1/jobs` | Daftar job terbaru |
| POST | `/api/v1/jobs` | Membuat job |

Aktifkan orchestrator:

```powershell
Invoke-RestMethod -Method Put -Uri http://localhost:8080/api/v1/orchestrator -ContentType "application/json" -Body '{"enabled":true}'
```

Ajukan job riset:

```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/v1/jobs -ContentType "application/json" -Body '{"kind":"research","input":{"topic":"fakta sains luar angkasa"}}'
```

Jenis job: `research`, `strategy`, `script`, `visual`, `production`, `seo`, `analytics`. Job saat orchestrator OFF ditolak dengan HTTP 409. Pada tahap ini job hanya dicatat sebagai `queued`, belum dieksekusi worker.

## Konfigurasi dan keamanan

Salin `.env.example` ke `.env`. Ganti password database sebelum penggunaan di luar mesin lokal. Jangan commit `.env`, API key, token, OAuth secret, atau kredensial channel.

Port dapat diubah melalui `WEB_PORT`, `API_PORT`, `PYTHON_PORT`, `POSTGRES_PORT`, dan `REDIS_PORT`.

Endpoint kontrol Tahap 1 belum dilindungi autentikasi. Gunakan hanya di lingkungan lokal tepercaya dan jangan expose API ke internet. Autentikasi, secret manager, permission scope, audit log, dan sandbox wajib disiapkan sebelum deployment VPS.

## Roadmap

1. **Tahap 1 — Fondasi:** selesai dibuat; perlu smoke test lokal.
2. **Tahap 2 — Audit orchestrator:** selesai. Kandidat POC dipilih: YouTube Automation Agent (MIT). Lihat [laporan audit](docs/ORCHESTRATOR_AUDIT.md) dan [kontrak integrasi](docs/ORCHESTRATOR_INTEGRATION.md).
3. **Tahap 3 — Orchestration:** Redis queue, worker, retry, scheduler, kuota, dan observability.
4. **Tahap 4 — Pipeline konten:** riset, strategi, script, visual, audio, FFmpeg, quality checks, asset storage.
5. **Tahap 5 — YouTube:** multi-channel, OAuth, upload privat, approval, dan jadwal publikasi berbasis data.
6. **Tahap 6 — Analytics:** evaluasi performa, eksperimen, dan optimasi strategi.

Detail teknis: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) dan [docs/ROADMAP.md](docs/ROADMAP.md).

## Lisensi

MIT. Lihat [LICENSE](LICENSE).
