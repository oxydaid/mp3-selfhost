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

## Deploy (Linux, systemd)

Build dari mesin mana pun (tanpa CGO), lalu salin ke server:

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o musik .   # arm64 untuk Raspberry Pi
scp musik user@server:/tmp/
```

Di server:

```sh
sudo install -m755 /tmp/musik /usr/local/bin/musik
sudo mkdir -p /etc/alexmusic
musik hash-password                 # salin hasilnya
sudo cp .env.example /etc/alexmusic/env && sudo nano /etc/alexmusic/env
sudo chmod 600 /etc/alexmusic/env
sudo cp deploy/alexmusic.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now alexmusic
curl -I http://127.0.0.1:8080/login   # harus 200
```

Data (database dan MP3) ada di `/var/lib/alexmusic`; backup folder itu (hentikan service sebentar saat menyalin).
Lalu arahkan Cloudflare Tunnel ke `http://127.0.0.1:8080`. Jika memakai Cloudflare Access, kecualikan path `/m/*`.
`BASE_URL` harus berawalan `https://` agar cookie login `Secure` terkirim.

Catatan: sesi login disimpan di memori, jadi restart aplikasi = login ulang.

## Tes

```sh
go test ./...
```

## Lisensi

[MIT](LICENSE)
