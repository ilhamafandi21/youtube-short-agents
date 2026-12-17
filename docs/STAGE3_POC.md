# Tahap 3 — POC engine YouTube Automation Agent

## Hasil source inspection

POC mengunci upstream darkzOGx/youtube-automation-agent pada commit:

33900b02ee17389d39e830b4906d90ca61c54fd8

API yang akan dipakai adapter Go:
- GET /health untuk health.
- POST /generate untuk submit produksi.
- GET /api/jobs/:jobId untuk status.
- POST /api/jobs/:jobId/resume untuk resume.
- API mutasi memakai header x-api-key jika API_KEY diaktifkan.
- Workspace dipilih melalui x-workspace-id; unknown workspace ditolak.

## Temuan risiko scheduler — wajib ditangani

Pada upstream yang dipatok, DailyAutomation menginisialisasi scheduler aktif. Selain itu, upstream menyediakan endpoint `POST /api/automation/:action` dan kontrol automation per-workspace yang dapat memanggil `resumeAutomation()`. Patch startup saja tidak cukup: endpoint tersebut dapat mengaktifkan scheduler internal tanpa melewati Master Orchestrator Go.

Karena Go harus menjadi satu-satunya pengendali, build image sekarang menjalankan `integrations/youtube-agent/patch-upstream.js` setelah checkout source yang dipatok. Patch tersebut:
- Menginisialisasi `DailyAutomation.isEnabled = false` secara permanen.
- Mengubah `resumeAutomation()` menjadi operasi yang ditolak.
- Menolak seluruh request ke endpoint upstream `POST /api/automation/:action` dengan HTTP 403.
- Menolak seluruh request ke route `POST /api/workspaces/:workspaceId/automation/:action` dengan HTTP 403.
- Menolak resume melalui `ChannelWorkspaceManager.setChannelAutomation()` dengan HTTP 403.
- Gagal saat build jika bentuk source upstream berubah atau target patch tidak ditemukan tepat satu kali.
- Tetap tidak mempublikasikan port engine ke host; engine hanya tersedia pada jaringan Docker internal.
- Mempertahankan konfigurasi provider slideshow lokal dan API key melalui environment, bukan Git.

GitHub Actions sudah membangun image dan menjalankan container nyata, memeriksa `/health`, serta memastikan endpoint resume global dan per-workspace mengembalikan HTTP 403. Ini belum membuktikan produksi MP4, TTS, atau runtime di mesin pengembang. Semua dispatch produksi tetap harus melalui Go Control Plane dan gerbang Master Orchestrator. Registry channel kini memetakan setiap channel ke workspace engine terisolasi; setiap workspace diberi konfigurasi provider Ollama lokal karena fallback environment dimatikan untuk credential isolation. Job produksi memilih channel aktif dan adapter memakai workspace ID itu pada seluruh operasi job. Workspace baru dibuat dengan credential isolation, approval wajib, dan automation pause.

## Build dan jalankan POC

Dari root repository, salin .env.example menjadi .env, lalu isi YOUTUBE_AGENT_API_KEY dengan secret acak yang panjang. Jangan commit file .env.

```powershell
docker compose --profile agent-poc build youtube-agent
docker compose --profile agent-poc up -d youtube-agent
docker compose ps
docker compose logs -f youtube-agent
```

Service tidak membuka port ke Windows host. Go API kini memiliki adapter HTTP internal untuk submit job produksi melalui `POST /generate`, mengirim `x-api-key` dan `x-workspace-id`, serta memeriksa Master Orchestrator di dalam transaksi sebelum dispatch. ID job engine disimpan pada input job platform. Endpoint `GET /api/v1/jobs/{id}` mengambil status terbaru dari `GET /api/jobs/:jobId`, memetakan status `queued`, `running`, `completed`, `failed`, `interrupted`, dan `cancelled` ke status platform, lalu menyimpan status/stage/progress/title/error ke PostgreSQL. Sinkronisasi juga berjalan otomatis melalui worker Go dengan interval `ENGINE_STATUS_POLL_INTERVAL` (default 15 detik); pembacaan detail job tetap melakukan refresh on-demand. Endpoint `POST /api/v1/jobs/{id}/resume` meneruskan resume ke engine hanya jika Master Orchestrator ON; `POST /api/v1/jobs/{id}/cancel` meneruskan permintaan pembatalan dan tetap diizinkan saat Master OFF agar pekerjaan berjalan dapat dihentikan. Worker juga mengunduh MP4 setelah status engine `completed`, menyimpannya pada volume `platform_artifacts`, dan menandai `artifact_available`; file tersedia melalui `GET /api/v1/jobs/{id}/artifact`. Unduhan dibatasi maksimum 2 GiB dan hanya menerima content type video atau octet-stream. Health check container hanya memeriksa proses engine; belum membuktikan alur produksi MP4.


## Runtime AI lokal — konfigurasi awal

Compose profile `agent-poc` kini menyediakan service Ollama internal dengan volume persisten `ollama_models`. Service engine menerima:
- `OLLAMA_BASE_URL=http://ollama:11434/v1`
- `OLLAMA_MODEL` (default `qwen3:4b`, dapat diubah melalui `.env`)
- `VIDEO_PROVIDER=slideshow` untuk rendering lokal FFmpeg tanpa API video berbayar.

Urutan awal pada PowerShell:
```powershell
docker compose --profile agent-poc up -d ollama
docker compose --profile agent-poc exec ollama ollama pull qwen3:4b
docker compose --profile agent-poc up -d youtube-agent
docker compose --profile agent-poc ps
```

Model hanya diunduh sekali dan disimpan pada volume Docker. Ollama tidak membuka port ke host. Model 4B tetap membutuhkan RAM/CPU yang memadai; performa aktual harus diukur pada mesin pengguna. Ini belum merupakan bukti bahwa seluruh proses produksi berhasil.

Narasi suara belum otomatis tersedia. Untuk MP4 dengan suara, siapkan server TTS lokal Kokoro/Piper dan arahkan `KOKORO_TTS_URL` atau `LOCAL_TTS_URL` ke alamat yang dapat diakses dari container engine. Jangan gunakan `localhost` untuk service yang berjalan di container lain. Atur `TTS_PROVIDER=local` setelah endpoint TTS siap. Jangan isi cloud API keys jika targetnya benar-benar tanpa biaya. Slideshow dapat menggunakan visual gradient bawaan jika tidak ada provider gambar; image generation dan stock footage tidak otomatis gratis/offline.

## Pengujian gerbang Master Orchestrator

GitHub Actions menjalankan integration test Go dengan service PostgreSQL 16. Test tersebut membuktikan:
- Saat Master OFF, pembuatan job produksi ditolak dengan HTTP 409, tidak ada row job yang dibuat, dan engine tidak menerima request generate.
- Saat Master ON, job produksi dapat dikirim ke engine.
- Setelah Master diubah OFF, permintaan resume ditolak dengan HTTP 409 dan engine tidak menerima request resume.
- Cancel tetap dapat diteruskan saat Master OFF sebagai mekanisme emergency stop.

Test ini memverifikasi gerbang database dan perilaku adapter menggunakan engine HTTP stub. Ini bukan pengganti uji Docker atau produksi MP4 nyata.

## Batas tahap ini

Belum dinyatakan lulus:
- Build image POC, health check, dan penolakan resume global serta per-workspace sudah lulus di CI (run 50031808824).
- Uji Docker lokal pada mesin pengembang masih diperlukan.
- Uji integrasi dengan engine upstream nyata dan verifikasi hasil MP4.
- Produksi MP4 lokal tanpa provider berbayar dengan Ollama + TTS lokal + FFmpeg.
- Approval dan upload privat end-to-end.
- Isolasi multi-channel dan resource baseline.

Jangan aktifkan scheduler atau publishing engine secara manual. Tahap ini menyiapkan image yang dipatok dan menutup risiko auto-scheduler sebelum integrasi API.
