# Dokumentasi Arsitektur

## Pemisahan tanggung jawab

### Go Control Plane
Go menjadi sumber kebenaran konfigurasi platform, kontrol global, dan lifecycle job. API tidak menjalankan prompt atau pemrosesan media secara langsung.

### Python Execution Plane
Python menjadi tempat adapter untuk paket orchestrator, agent, skill, dan tool AI. Tahap 1 hanya menyediakan FastAPI service minimal sebagai batas antarlayanan. Tidak ada agent tiruan yang diklaim siap produksi.

### Dashboard
Dashboard berkomunikasi dengan Go API. UI tidak mengakses PostgreSQL atau Redis secara langsung.

### Data
- `app_settings`: konfigurasi global, termasuk status Master Orchestrator.
- `jobs`: jenis job, input JSON, status, dan waktu pembuatan.
- Redis: disiapkan untuk antrean dan event tahap berikutnya.

## Alur job sekarang

1. Pengguna mengaktifkan Master Orchestrator.
2. Dashboard mengirim permintaan ke Go API.
3. Go memeriksa status global.
4. Jika OFF, job ditolak dengan HTTP 409.
5. Jika ON, job disimpan di PostgreSQL sebagai `queued`.
6. Belum ada worker yang mengambil job pada Tahap 1.

## Kontrak job awal

```json
{
  "kind": "research",
  "input": {"topic": "topik konten"}
}
```

Jenis job: `research`, `strategy`, `script`, `visual`, `production`, `seo`, `analytics`.

## Keputusan yang ditunda

- Paket orchestrator: audit lisensi, aktivitas proyek, keamanan, dukungan tools, kebutuhan resource, dan kemampuan membawa sub-agent/skill.
- Provider model: belum ada provider default atau pemanggilan API berbayar.
- YouTube OAuth/publikasi: belum diimplementasikan.
- Scheduler produksi: belum diimplementasikan. Interval minimum awal 2 jam akan menjadi konfigurasi.
- Approval publikasi: wajib sebelum video dipublikasikan.
- Autentikasi, secret manager, permission scope, audit trail, dan sandbox: wajib sebelum deployment VPS.
