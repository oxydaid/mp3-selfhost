# PRD Web Hosting MP3 untuk GTA RP

Dec 23, 2026 · @Mahardika

Web kecil untuk mengunggah, mengelola, dan menghapus file MP3. Setiap file punya link publik langsung berakhiran `.mp3` untuk diputar di dalam game. Web di-host di server lokal dan diakses lewat Cloudflare Tunnel.

## Tujuan dan batasan

Selesai berarti: upload MP3, salin link, tempel di game, lagu berbunyi.

- Pengguna: satu admin (pemilik). Pemain lain hanya memakai link, tanpa login.
- Termasuk: login, upload, daftar, cari, preview, salin link, ubah judul, hapus.
- Tidak termasuk: registrasi, multi-user, playlist, konversi format, dan download dari YouTube, TikTok, atau media sosial lain.

## Teknologi

| Bagian | Pilihan |
| --- | --- |
| Backend | Go 1.25+ dengan library standar (`net/http`), tanpa framework |
| Tampilan | `html/template` + CSS + JavaScript biasa, responsif, tanpa Node dan proses build |
| Database | SQLite dengan driver `modernc.org/sqlite` (tanpa CGO) |
| Password | `golang.org/x/crypto/bcrypt` |
| Penyimpanan | Folder `data/` di server lokal (MP3 dan database) |
| Server | Satu binary Go; template, CSS, dan JS ditanam dengan `embed` |
| Akses publik | cloudflared (Cloudflare Tunnel) ke port aplikasi Go |

## Fitur dan kriteria diterima

| Fitur | Kriteria diterima |
| --- | --- |
| Login admin | Username dan hash bcrypt password diambil dari environment (`.env`). Maksimal 5 percobaan gagal per menit. |
| Upload | Bisa drag and drop, banyak file sekaligus, ada progress bar. Hanya MP3, maksimal 20 MB per file (bisa diatur). |
| Daftar lagu | Menampilkan judul, durasi (jika terbaca), ukuran, tanggal. Bisa dicari, 20 per halaman. |
| Salin link | Satu klik, muncul notifikasi “Link disalin”. |
| Preview | Pemutar audio di tiap baris. |
| Ubah judul | Hanya judul yang berubah, link tetap. |
| Hapus | Ada konfirmasi. File dan data di database ikut terhapus. |

## Aturan link MP3

Format link: `https://musik.domainmu.com/m/judul-lagu-a1b2c3.mp3`

- Link berakhir persis `.mp3`, tanpa query string, tanpa redirect, tanpa login.
- Nama file: slug judul (maksimal 40 karakter) + 6 karakter acak. Nama tidak pernah dipakai ulang.
- File disajikan aplikasi Go dengan `http.ServeContent`, sehingga range request didukung.
- Header: `Content-Type: audio/mpeg`, `Accept-Ranges: bytes`, `Cache-Control: public, max-age=3600`.

Cloudflare [meng-cache MP3 secara default](https://developers.cloudflare.com/cache/about/default-cache-behavior). Karena itu, link yang sudah dihapus masih mungkin bisa diputar sampai sekitar 1 jam.

## Data dan halaman

Tabel `tracks`: `id`, `title`, `filename` (unik), `size_bytes`, `duration_seconds` (boleh kosong), `created_at`, `updated_at`.

| Route | Fungsi | Akses |
| --- | --- | --- |
| `GET /login`, `POST /login`, `POST /logout` | Autentikasi | Publik / admin |
| `GET /` | Daftar, cari, dan form upload | Admin |
| `POST /tracks` | Upload | Admin |
| `PATCH /tracks/{id}` | Ubah judul | Admin |
| `DELETE /tracks/{id}` | Hapus | Admin |
| `GET /m/{filename}.mp3` | File musik | Publik |

## Keamanan

- Validasi ekstensi dan isi file di server: cek tag ID3 atau header frame MP3, karena `http.DetectContentType` tidak mengenali MP3 tanpa ID3.
- Nama asli file tidak dipakai di disk. Route `/m/` hanya melayani nama yang tercatat di database.
- Ukuran upload dibatasi dengan `http.MaxBytesReader`.
- CSRF dicegah dengan `http.CrossOriginProtection`.
- Sesi memakai token acak, cookie `Secure`, `HttpOnly`, `SameSite=Lax`, dan ada masa berlaku.
- Output HTML lewat `html/template`; query SQL selalu memakai parameter.
- Pembatas percobaan login membaca IP dari header `CF-Connecting-IP`.
- Aplikasi hanya listen di `127.0.0.1` (atau jaringan internal Docker).
- Jika memakai Cloudflare Access, path `/m/*` harus dikecualikan.

## Deployment

1. Build dengan `CGO_ENABLED=0 go build`, lalu salin binary ke server.
2. Isi `.env`: `BASE_URL`, `ADMIN_USER`, `ADMIN_PASSWORD_HASH`, `MAX_UPLOAD_MB`, `DATA_DIR`. Hash dibuat dengan perintah bawaan aplikasi, misalnya `./musik hash-password`.
3. Jalankan sebagai service (systemd atau setara) yang memuat `.env` dan otomatis menyala lagi. Docker opsional.
4. Buat tunnel dan arahkan hostname (misalnya `musik.domainmu.com`) ke `http://127.0.0.1:8080`.
5. Backup rutin folder `data/`.

## Risiko yang perlu dicek

| Risiko | Penanganan |
| --- | --- |
| Client game gagal memutar link HTTPS (belum terverifikasi) | Uji di tahap pertama. Jika gagal, coba HTTP dengan mematikan “Always Use HTTPS” untuk domain itu; admin tetap diakses lewat HTTPS. |
| Cloudflare membatasi [video dan file besar lewat CDN](https://www.cloudflare.com/en-au/service-specific-terms-application-services) di luar layanan berbayarnya | Pakai untuk kebutuhan pribadi atau komunitas kecil. Jangan jadikan hosting publik. |
| Upload lewat tunnel dibatasi [100 MB di paket Free](https://developers.cloudflare.com/workers/platform/limits/) | Aman, karena batas per file 20 MB dan file dikirim satu per satu. |
| Server lokal atau internet rumah mati | Semua link ikut mati. Atur aplikasi dan cloudflared agar otomatis menyala lagi. |
| Hak cipta lagu | Unggah hanya lagu yang boleh kamu bagikan. |

## Urutan pengerjaan untuk agent

1. **Uji link dulu:** program Go kecil yang menyajikan satu file MP3 + tunnel. Putar di game. Lanjut hanya jika berbunyi.
2. Struktur proyek, konfigurasi, SQLite dan tabel `tracks`, login.
3. Upload, daftar, pencarian, salin link. Durasi dibaca di browser saat upload.
4. Preview, ubah judul, hapus.
5. Keamanan, file service, dan README cara deploy.
6. Tes dengan `go test`: tolak file non-MP3, tolak tamu di route admin, hapus file ikut menghapus data.

Catatan: `ServeMux` tidak menerima pola `{filename}.mp3`, jadi daftarkan `GET /m/{file}` lalu cek akhiran `.mp3`.

**Selesai jika:** link dari web terputar di game, `curl -I` menunjukkan status 200 dan `audio/mpeg`, serta file yang dihapus hilang dari daftar dan disk.
