# Audit Paket Orchestrator dan Agent

**Tanggal audit:** 17 Desember 2026  
**Cakupan:** paket open-source untuk produksi YouTube Shorts orisinal, operasi multi-agent, scheduler, approval, integrasi model lokal/gratis, dan self-hosting.

## Keputusan Tahap 2

**Keputusan:** dipilih untuk proof-of-concept.

**Kandidat utama:** [darkzOGx/youtube-automation-agent](https://github.com/darkzOGx/youtube-automation-agent)

Paket ini paling dekat dengan kebutuhan produk karena sudah menyediakan beberapa agent spesialis, Autonomous Channel Operator, pipeline produksi, scheduler, dashboard, API, MCP server, multi-channel workspace, analytics, serta approval sebelum publikasi.

**Status keputusan:** dipilih sebagai kandidat integrasi pertama, belum dinyatakan lolos produksi. Jangan memasang versi bergerak dari branch `master`. Sumber yang diaudit dipatok pada commit:

```text
33900b02ee17389d39e830b4906d90ca61c54fd8
```

Catatan versi: `package.json` pada branch yang diaudit menyatakan `3.0.0`, sedangkan halaman GitHub Releases yang diperiksa menampilkan `v2.12.0` sebagai rilis terbaru. Karena branch berisi perubahan setelah rilis bertag, integrasi harus menggunakan commit yang dipatok dan menjalani smoke test sendiri, bukan menganggap branch tersebut sebagai rilis stabil.

## Mengapa kandidat utama dipilih?

| Kriteria | Hasil audit |
|---|---|
| Lisensi | MIT; dapat digunakan dan dimodifikasi dengan mempertahankan pemberitahuan lisensi. |
| Agent spesialis | Tersedia modul strategy, script, thumbnail, SEO, production management, publishing/scheduling, dan analytics/optimization. |
| Pengendali tingkat channel | Autonomous Channel Operator menyusun rencana editorial dan mengirim item ke pipeline produksi. |
| Workflow | Riset, strategi, naskah, thumbnail, SEO, produksi, review, dan penjadwalan. |
| Persistensi | Checkpoint per tahap; run yang gagal/terputus dapat dilanjutkan. |
| Human approval | Review fakta dan hak media serta persetujuan operator sebelum publikasi. |
| Multi-channel | Workspace channel terpisah dengan konfigurasi dan riwayat masing-masing. |
| Integrasi | HTTP API, CLI, MCP server, YouTube Data API dan Analytics API. |
| Operasi lokal | Docker Compose; mendukung Ollama untuk teks dan endpoint Kokoro lokal untuk narasi. Rendering slideshow menggunakan Chromium dan FFmpeg. |
| Kualitas proyek | Ada workflow CI untuk lint dan test; dokumentasi rilis v2.11.0 menyebut 48/48 test lulus. Jumlah itu bukan klaim hasil test untuk commit yang kita pin. |
| Risiko pemeliharaan | Proyek menyebut dirinya dibangun oleh satu maintainer; perlu pin versi, tes regresi, dan kemampuan mengganti paket. |

Sumber teknis yang diperiksa:
- [README dan fitur](https://github.com/darkzOGx/youtube-automation-agent)
- [Daftar agent](https://github.com/darkzOGx/youtube-automation-agent/tree/master/agents)
- [Agent skill](https://github.com/darkzOGx/youtube-automation-agent/blob/master/skills/youtube-automation-agent/SKILL.md)
- [Autonomous Channel Operator](https://github.com/darkzOGx/youtube-automation-agent/blob/master/utils/autonomous-channel-operator.js)
- [Panduan fitur](https://github.com/darkzOGx/youtube-automation-agent/blob/master/docs/features.md)
- [Panduan provider dan model lokal](https://github.com/darkzOGx/youtube-automation-agent/blob/master/docs/providers.md)
- [HTTP API](https://github.com/darkzOGx/youtube-automation-agent/blob/master/docs/api.md)
- [Docker Compose](https://github.com/darkzOGx/youtube-automation-agent/blob/master/docker-compose.yml)
- [CI](https://github.com/darkzOGx/youtube-automation-agent/blob/master/.github/workflows/ci.yml)
- [Rilis](https://github.com/darkzOGx/youtube-automation-agent/releases)

## Batasan yang wajib diuji

1. **Bukan orchestrator universal.** Paket ini berfokus pada operasi channel YouTube. Ia akan menjadi salah satu paket agent yang dikelola oleh platform, bukan menggantikan registry paket dan Master Control Plane Go.
2. **Runtime Node.js.** Paket memakai Node.js, bukan Python. Ini tidak mengubah keputusan Go + Python untuk core platform; runtime paket akan diisolasi sebagai layanan tersendiri. Python tetap menjadi batas untuk adapter AI/media lain.
3. **Dashboard dan database sendiri.** Paket memiliki dashboard serta penyimpanan SQLite/workspace sendiri. Dashboard React dan PostgreSQL milik proyek ini tetap menjadi antarmuka dan sumber data platform. Jangan berbagi atau mengedit database internal paket secara langsung.
4. **Scheduler internal.** Paket memiliki jadwal otomatis bawaan. Harus dibuktikan bahwa jadwal internal dapat dijeda/dikendalikan sehingga semua pekerjaan otomatis tetap tunduk pada Master Orchestrator dan scheduler Go. Jangan sampai ada jalur yang melewati saklar global.
5. **Model gratis bukan berarti semua fitur gratis.** Jalur lokal memerlukan Ollama, model yang diunduh, layanan TTS lokal seperti Kokoro, serta resource CPU/GPU dan storage. Pembuatan gambar/video generatif tertentu, layanan suara cloud, dan provider hosted dapat menimbulkan biaya. Tidak boleh ada credential provider berbayar di konfigurasi awal.
6. **Riset dan YouTube memerlukan jaringan.** Upload dan analytics memerlukan OAuth/API YouTube. Tahap POC tidak boleh mengunggah video publik.
7. **Keamanan.** API paket harus berada di jaringan internal Docker dan dilindungi API key. Credential dan token tidak boleh masuk Git, log, atau dashboard tanpa masking.
8. **Lisensi dan provenance media.** Walaupun kode paket berlisensi MIT, media, model, font, musik, dan aset pihak ketiga tetap memiliki ketentuan lisensi masing-masing.

## Perbandingan kandidat lain

| Paket | Lisensi | Kelebihan | Alasan tidak dipilih sebagai paket utama |
|---|---|---|---|
| [Agno](https://github.com/agno-agi/agno) | Apache-2.0 | AgentOS, team/workflow, durable execution, approval, scheduler, API/MCP. | Platform/framework; definisi agent YouTube dan workflow produksi tetap perlu dibuat. Tidak memberi paket siap pakai untuk channel Shorts. |
| [CrewAI](https://github.com/crewAIInc/crewAI) | MIT | Crews, Flows, tools, memory, checkpointing, human input, skill resmi. | Framework untuk merancang crew dan flow sendiri; tidak memenuhi preferensi memakai paket agent produksi yang sudah jadi. |
| [OpenClaw](https://github.com/openclaw/openclaw) | MIT | Gateway self-hosted, multi-agent routing, skills, cron, dan plugin. | Fokus utamanya asisten/gateway lintas kanal, bukan pipeline produksi YouTube siap pakai. Sandbox juga perlu dikonfigurasi secara sadar. |
| [OpenMontage](https://github.com/OpenMontageInc/OpenMontage) | AGPL-3.0 | Banyak tool produksi, pipeline YAML, skills, pemeriksaan kualitas video, dan dukungan Copilot. | Dijalankan melalui AI coding assistant; bukan daemon Master Orchestrator yang terbukti siap mengelola job berkelanjutan. AGPL memiliki kewajiban copyleft lebih kuat dan perlu evaluasi lisensi sebelum integrasi. |
| [ShortPulse](https://github.com/tylkokcr/ShortPulse) | MIT | Pipeline video lokal dari topik/script dengan Ollama, Piper, Whisper, visual lokal/stock, dan FFmpeg. | Pipeline produksi lokal yang lebih sempit; tidak menyediakan operator channel, multi-agent lengkap, approval publikasi, analytics, dan scheduler seperti kandidat utama. |

## Keputusan arsitektur

- **Go Control Plane tetap menjadi Master Orchestrator platform.** Ia satu-satunya pintu masuk job, kebijakan, kuota, status global, dan kontrol ON/OFF.
- **YouTube Automation Agent menjadi paket agent produksi pertama** yang akan diuji melalui adapter layanan terisolasi.
- **Python Execution Service tetap dipertahankan** sebagai batas untuk adapter/model/media lain; bukan tempat menulis ulang agent yang sudah tersedia di paket.
- **React Dashboard tetap menjadi UI utama.** Dashboard internal paket dapat dimatikan atau hanya diakses secara lokal untuk diagnosis.
- **PostgreSQL tetap menjadi data platform.** SQLite/workspace paket dianggap penyimpanan internal engine; integrasi melalui API dan artefak, bukan akses database lintas layanan.
- **Tidak ada paket yang di-vendor atau di-clone ke repository pada Tahap 2.** Pengambilan kode dilakukan pada POC setelah kontrak integrasi dan uji lisensi/dependensi disepakati.

## Kriteria lulus proof-of-concept

- [ ] Build dan start paket dari commit yang dipatok di Docker.
- [ ] Health check dan pengiriman job dapat dilakukan melalui adapter internal.
- [ ] Master Orchestrator OFF memblokir seluruh job otomatis dan manual.
- [ ] Scheduler internal paket dapat dijeda atau dibatasi agar tidak melewati scheduler Go.
- [ ] Satu channel dapat menghasilkan MP4 nyata menggunakan jalur lokal tanpa memanggil provider berbayar.
- [ ] Bukti biaya/permintaan provider tercatat; tidak ada fallback cloud tersembunyi.
- [ ] Approval manusia tetap wajib; tidak ada upload publik otomatis.
- [ ] Credential disimpan sebagai secret dan tidak muncul pada log atau Git.
- [ ] Status job, checkpoint, kegagalan, resume, dan artefak dapat dipetakan ke platform.
- [ ] Uji pemisahan data dua channel dan batas resource lokal.
- [ ] Dokumentasikan hasil uji dan keputusan lanjut / batal.

## Kesimpulan

Audit Tahap 2 selesai dan satu kandidat utama sudah dipilih untuk POC: **YouTube Automation Agent**. Kandidat ini paling dekat dengan kebutuhan karena sudah membawa agent spesialis dan alur YouTube end-to-end. Integrasi belum dilakukan sampai semua kriteria POC di atas teruji. Ini menjaga platform tidak terikat pada paket yang ternyata tidak aman, tidak gratis pada jalur yang dipilih, atau tidak dapat dikendalikan oleh Master Orchestrator.
