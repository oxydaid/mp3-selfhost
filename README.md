# AlexMusic

Hosting MP3 sederhana untuk GTA RP. Spesifikasi: [PRD.md](PRD.md).

## Struktur

```
main.go                  wiring + perintah hash-password
internal/config          env -> Config
internal/track           entitas, aturan bisnis, port Repository (tanpa HTTP/SQL)
internal/store           Repository versi SQLite
internal/auth            login, sesi, pembatas percobaan
internal/web             handler, template, aset (embed)
```

Dependensi mengarah ke dalam: `web` -> `track` <- `store`.

## Deploy

```sh
CGO_ENABLED=0 go build -o musik .
./musik hash-password          # salin hasilnya ke ADMIN_PASSWORD_HASH
cp .env.example .env           # isi nilainya
```

Jalankan dengan environment dari `.env` (systemd: `EnvironmentFile=/path/.env`),
lalu arahkan Cloudflare Tunnel ke `http://127.0.0.1:8080`. Backup folder `data/`.
Jika memakai Cloudflare Access, kecualikan path `/m/*`.

Catatan: sesi login disimpan di memori, jadi restart aplikasi = login ulang.

## Tes

```sh
go test ./...
```

## Lisensi

[MIT](LICENSE)
