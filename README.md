# Warung

Aplikasi pencatatan warung makan berbahasa Indonesia, menggunakan Go, HTML templates, HTMX 2.0.4, dan SQLite. Desain responsif dengan navigasi bawah di HP. Tanpa proses build frontend.

Panduan ini mencakup pemasangan dan penggunaan sehari-hari:

- [Menjalankan dengan Go](#menjalankan)
- [Menjalankan dengan Docker Compose](#docker-dan-docker-compose)
- [Cara menggunakan aplikasi](#cara-menggunakan-aplikasi)
- [Konfigurasi server](#konfigurasi)
- [Login dan sesi](#login-dan-sesi)
- [Mengatasi kendala](#mengatasi-kendala)

## Menjalankan

Diperlukan Go 1.23+ dan compiler C (driver `go-sqlite3` memakai CGO; di macOS gunakan Xcode Command Line Tools).

```sh
go mod download
go run .
```

Buka http://127.0.0.1:8080. Password default adalah `password`, tanpa username. Setelah masuk, ubah melalui **Pengaturan warung → Ubah password** (minimal 8 karakter, maksimal 72 byte). Enam contoh menu otomatis dibuat pada database baru, tanpa transaksi fiktif. Harga dan menu dapat diubah melalui **Daftar menu**.

Jika cache Go bawaan tidak dapat ditulis di lingkungan sandbox:

```sh
GOCACHE=/private/tmp/warung-go-cache go run .
```

## Docker dan Docker Compose

Diperlukan Docker Engine atau Docker Desktop dengan Docker Compose v2.

```sh
docker compose up -d --build
```

Buka **http://localhost:8080**, lalu login dengan password default **`password`** pada database baru. Dari HP di Wi-Fi yang sama, buka **http://IP-LAN-SERVER:8080**. Ubah password lewat Pengaturan warung setelah masuk.

SQLite, menu, transaksi, password, dan sesi login disimpan pada named volume `warung_data` (nama sebenarnya mendapat prefiks project Compose). Volume ini terpisah dari folder `data/` untuk menjalankan Go secara lokal; data lokal tidak disertakan ke image atau otomatis dipindahkan.

```sh
# Lihat status dan log
docker compose ps
docker compose logs -f warung

# Bangun ulang setelah memperbarui kode
docker compose up -d --build

# Hentikan dan hapus container; data volume tetap tersimpan
docker compose down
```

Untuk mengganti port atau mengatur cookie HTTPS, salin `.env.example` ke `.env`, ubah nilainya, lalu jalankan `docker compose up -d` kembali. Biarkan `WARUNG_PASSWORD` tidak diisi agar perubahan password melalui aplikasi tidak ditimpa saat container restart. Jangan gunakan `docker compose down -v` jika data masih diperlukan, karena opsi `-v` menghapus volume.

Build image memakai beberapa tahap, mengaktifkan CGO untuk SQLite, dan menjalankan aplikasi sebagai pengguna non-root. Healthcheck bawaan image memeriksa halaman login. Konfigurasi volume mengikuti [dokumentasi Docker Compose](https://docs.docker.com/reference/compose-file/volumes/).

Jika hanya menggunakan Docker:

```sh
docker build -t warung:local .
docker volume create warung_data
docker run -d --name warung --restart unless-stopped -p 8080:8080 -v warung_data:/data warung:local
```

Untuk backup Compose yang konsisten, hentikan aplikasi, salin seluruh direktori data, lalu jalankan kembali:

```sh
docker compose stop warung
docker compose cp warung:/data ./backup-data
docker compose start warung
```

Simpan backup tersebut di lokasi privat karena berisi password yang di-hash dan catatan usaha.

## Cara menggunakan aplikasi

### 1. Buka aplikasi dan login

1. Jalankan server dengan Go atau Docker Compose sesuai petunjuk di atas.
2. Buka `http://localhost:8080` di komputer tempat server berjalan.
3. Masukkan password awal **`password`**, tanpa username. Jika password pernah diubah atau server memakai `WARUNG_PASSWORD`, gunakan password tersebut.
4. Tekan **Masuk ke warung**.

Browser mengingat sesi selama **30 hari**. Server tetap perlu menyala agar aplikasi bisa dipakai. Di HP, navigasi utama berada di bagian bawah layar; di komputer, navigasi berada di sidebar.

### 2. Atur nama warung dan password

Buka **Pengaturan warung** dari sidebar atau ketuk avatar **P** di pojok kanan atas, termasuk saat menggunakan HP.

- **Nama warung:** ubah namanya, lalu tekan **Simpan perubahan**.
- **Password:** pada bagian **Ubah password**, isi password saat ini, password baru, dan konfirmasinya. Tekan **Simpan password baru**. Password baru minimal 8 karakter; perangkat saat ini tetap masuk dan perangkat lain perlu login kembali.
- **Keluar:** tekan **Keluar dari perangkat ini** untuk mengakhiri sesi di browser tersebut.

Penggantian nama dan password memakai tombol simpan masing-masing.

### 3. Siapkan daftar menu

Database baru menyediakan enam contoh menu yang dapat disesuaikan dengan dagangan Anda.

1. Buka **Daftar menu**.
2. Tekan **Tambah menu**.
3. Isi nama menu, kategori (**Makanan**, **Minuman**, atau **Camilan**), dan harga jual dalam rupiah.
4. Tekan **Simpan menu**.

Untuk mengubah menu yang sudah ada, tekan **Edit menu** pada kartunya. Masukkan harga sebagai angka, misalnya `18000` untuk Rp 18.000, tanpa titik pemisah ribuan.

Gunakan tab kategori atau kolom pencarian untuk menemukan menu. Sakelar pada kartu mengaktifkan atau menonaktifkan menu; nonaktifkan menu yang sedang habis agar tidak muncul saat mencatat penjualan. Menu dapat diaktifkan lagi nanti. Perubahan harga menu tidak mengubah harga pada transaksi yang sudah tersimpan.

### 4. Catat penjualan

1. Dari **Ringkasan** atau **Penjualan**, tekan **Catat penjualan**.
2. Pilih jumlah setiap menu dengan tombol **+** dan **−**, atau ketik jumlahnya.
3. Periksa total yang dihitung otomatis.
4. Isi nama pelanggan jika diperlukan; jika dikosongkan, catatan memakai **Pelanggan umum**.
5. Tentukan tanggal penjualan dan metode pembayaran: **Tunai**, **QRIS**, atau **Transfer**.
6. Tekan **Simpan penjualan**.

Setelah berhasil, halaman Penjualan menampilkan catatan pada tanggal yang dipilih. Satu penyimpanan dihitung sebagai satu transaksi, meskipun berisi beberapa menu atau porsi. Pencatatan QRIS/Transfer dilakukan manual setelah pembayaran diterima; aplikasi tidak menarik dana atau memverifikasi pembayaran.

### 5. Catat pengeluaran

1. Buka **Pengeluaran**, lalu tekan **Catat pengeluaran**. Tombol ini juga tersedia pada Ringkasan.
2. Isi keterangan, misalnya `Belanja sayur di pasar`.
3. Pilih kategori: **Bahan baku**, **Operasional**, **Gaji**, atau **Lainnya**.
4. Isi nominal rupiah sebagai angka, misalnya `50000`, dan pilih tanggalnya.
5. Tekan **Simpan pengeluaran**.

Gunakan tanggal pengeluaran yang sebenarnya agar laporan sesuai dengan periode belanja.

### 6. Periksa ringkasan dan laporan

**Ringkasan** menampilkan angka hari ini, lima aktivitas terakhir hari ini, dan grafik penjualan tujuh hari terakhir.

| Angka | Cara membaca |
| --- | --- |
| Total penjualan | Jumlah nominal transaksi penjualan pada periode tersebut |
| Pengeluaran | Jumlah seluruh pengeluaran pada periode tersebut |
| Sisa kas | Total penjualan dikurangi pengeluaran |
| Rata-rata transaksi | Total penjualan dibagi jumlah transaksi penjualan, bukan jumlah porsi |

Contoh: satu pesanan berisi dua nasi goreng @Rp 18.000 dan dua es teh @Rp 5.000 menghasilkan penjualan Rp 46.000. Jika pengeluaran pada hari yang sama Rp 20.000, sisa kas adalah Rp 26.000 dan rata-rata transaksi Rp 46.000, jika belum ada transaksi penjualan lain. Ini hanya contoh perhitungan, bukan data yang otomatis ditambahkan.

Untuk melihat periode lain:

1. Buka **Laporan**. Secara default, laporan mencakup awal bulan berjalan sampai hari ini.
2. Tentukan **Dari tanggal** dan **Sampai tanggal**.
3. Tekan **Tampilkan**.
4. Untuk mencari catatan tertentu, isi **Cari catatan**, lalu tekan **Tampilkan** lagi.

Halaman **Penjualan** dan **Pengeluaran** juga memiliki filter tanggal dan pencarian; keduanya secara default menampilkan hari ini. Tanggal awal dan akhir ikut dihitung. Semua tanggal menggunakan WIB.

Pencarian menyaring baris riwayat berdasarkan nama/keterangan atau detail/kategori. Kartu ringkasan tetap menghitung seluruh transaksi dalam rentang tanggal. Sisa kas belum memperhitungkan modal awal, persediaan, piutang, atau utang, sehingga tidak sama dengan laba akuntansi.

### 7. Unduh laporan CSV

1. Buka **Laporan** dan pilih rentang tanggal yang diperlukan.
2. Tekan **Tampilkan**, lalu **Unduh CSV**.
3. Buka file `laporan-warung.csv` menggunakan Excel, Google Sheets, atau aplikasi spreadsheet lain.

CSV berisi tanggal, jenis transaksi, keterangan, detail/kategori, nominal rupiah, dan pembayaran. Ekspor mencakup **seluruh penjualan dan pengeluaran pada rentang tanggal terpilih**, termasuk saat tombol ditekan dari halaman Penjualan atau Pengeluaran. Kata kunci pencarian tidak membatasi isi CSV.

### 8. Perbaiki catatan yang keliru

Buka **Penjualan**, **Pengeluaran**, atau **Laporan**, lalu temukan catatan dengan filter tanggal dan pencarian. Tekan ikon tempat sampah di sisi kanan baris dan konfirmasi penghapusan. Di HP, geser tabel secara horizontal jika kolom aksi belum terlihat.

Penghapusan langsung memperbarui ringkasan dan tidak dapat dibatalkan dari aplikasi. Untuk memperbaiki tanggal, jumlah, atau nominal transaksi, hapus catatan yang salah lalu catat ulang dengan nilai yang benar.

### 9. Tutup pencatatan harian

1. Pastikan seluruh pesanan dan belanja hari itu sudah dicatat.
2. Buka **Laporan**, atur kedua tanggal ke hari tersebut, lalu cocokkan catatan dengan uang tunai dan pembayaran yang diterima.
3. Unduh CSV jika ingin menyimpan rekap harian.
4. Backup database secara berkala menggunakan petunjuk Docker di atas atau petunjuk data lokal di bawah. CSV merupakan rekap; backup database juga menyimpan menu, password, dan sesi login.

## Fitur

- Ringkasan penjualan, pengeluaran, sisa kas, dan rata-rata transaksi.
- Grafik penjualan tujuh hari terakhir.
- Catat pesanan beberapa menu, jumlah porsi, pelanggan opsional, dan metode bayar.
- Harga dihitung oleh server; rincian harga saat penjualan tetap tersimpan ketika menu berubah.
- Pengeluaran per kategori dan tanggal.
- Tambah/edit menu serta aktifkan/nonaktifkan menu.
- Filter tanggal dan pencarian riwayat; hapus catatan keliru dengan konfirmasi.
- Laporan dan ekspor CSV (termasuk proteksi formula spreadsheet).
- Pengaturan nama warung melalui avatar **P** di pojok atas atau sidebar.

Semua tanggal menggunakan WIB. Sisa kas adalah penjualan dikurangi pengeluaran, bukan perhitungan laba akuntansi. Pembayaran dicatat manual; aplikasi tidak memproses QRIS atau transfer bank.

## Konfigurasi

| Variabel | Default | Keterangan |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | Alamat server |
| `DB_PATH` | `data/warung.db` | Lokasi file SQLite |
| `WARUNG_PASSWORD` | `password` pada database baru | Opsional: tetapkan/reset password saat server dimulai |
| `COOKIE_SECURE` | `false` | Set `true` ketika memakai HTTPS di reverse proxy |

Untuk akses HP di Wi-Fi yang sama, jalankan `ADDR=0.0.0.0:8080 go run .` lalu buka `http://IP-LAN-SERVER:8080` di HP. Aplikasi memakai satu password bersama untuk satu warung. Gunakan HTTPS sebelum membuka akses internet. Jika HTTPS ditangani reverse proxy, set `COOKIE_SECURE=true` agar cookie sesi hanya dikirim melalui HTTPS.

HTMX disertakan lokal sehingga pencatatan tidak memerlukan CDN. Google Fonts bersifat opsional; font sistem dipakai saat offline. File statis dan template di-embed ke binary: jalankan build ulang setelah mengubahnya.

## Login dan sesi

- Tanpa username: login awal memakai password default `password`. Default hanya dibuat jika database belum memiliki password; password yang sudah diubah tetap dipakai setelah restart.
- Ubah password melalui **Pengaturan warung → Ubah password**, dengan password saat ini dan konfirmasi password baru. Perangkat ini mendapat sesi baru selama 30 hari; sesi perangkat lain dicabut.
- Browser menyimpan cookie sesi selama **30 hari**. Kunjungan berikutnya langsung membuka aplikasi selama cookie dan sesi masih valid, termasuk sesudah server restart.
- Password disimpan sebagai hash bcrypt di SQLite. Cookie hanya berisi token acak, dengan `HttpOnly` dan `SameSite=Strict`; database menyimpan hash token tersebut.
- Semua halaman data, form, ekspor, dan tindakan pencatatan membutuhkan sesi valid. Halaman login dan aset statis dapat diakses tanpa login.
- Keluar melalui **Pengaturan warung → Keluar dari perangkat ini**. Token perangkat tersebut langsung dicabut. Perangkat lain tetap masuk.
- Login dibatasi 10 percobaan per alamat IP per 15 menit. Di balik proxy, beberapa pengguna bisa berbagi batas yang sama.
- Jika lupa password, tetapkan `WARUNG_PASSWORD` melalui environment server lalu restart. Perubahan password mencabut semua sesi lama. Jangan simpan nilai password di source control. Jika environment ini tetap diisi, nilainya menjadi password yang dipakai saat startup berikutnya.
- Menghapus cookie atau memakai mode privat dapat membuat pengguna harus memasukkan password kembali.

## Build dan data

```sh
go build -o warung .
./warung
```

Data persisten di `data/warung.db`, tidak dimasukkan ke Git. Hentikan server sebelum menyalin seluruh direktori `data/` untuk backup yang konsisten, lalu jalankan kembali. Jangan hapus file database untuk memperbarui aplikasi. Tidak ada unit test, sesuai permintaan.

## Mengatasi kendala

| Kendala | Yang perlu diperiksa |
| --- | --- |
| Halaman tidak dapat dibuka | Pastikan server Go atau container masih berjalan. Untuk Docker, periksa `docker compose ps` dan `docker compose logs --tail=100 warung`. |
| Tidak bisa membuka dari HP | HP dan server harus berada di jaringan yang sama. Gunakan IP LAN server, bukan `localhost` di HP. Server Go perlu dijalankan dengan `ADDR=0.0.0.0:8080`; Compose sudah mengaturnya. Pastikan port diizinkan oleh firewall. |
| Port 8080 sudah dipakai | Untuk Compose, isi `PORT=8081` di `.env`, lalu jalankan `docker compose up -d`. Untuk Go, jalankan `ADDR=127.0.0.1:8081 go run .`. Setelah itu buka port 8081. |
| Menu tidak muncul saat mencatat penjualan | Pastikan menu sudah ditambahkan dan sakelarnya aktif di Daftar menu. |
| Transaksi tidak terlihat | Periksa rentang tanggal dan kosongkan pencarian. Penjualan/Pengeluaran awalnya hanya menampilkan hari ini. |
| Password `password` ditolak | Default hanya berlaku pada database baru. Gunakan password yang sudah diubah atau cek konfigurasi `WARUNG_PASSWORD`. Untuk reset, lihat bagian Login dan sesi. |
| Password berubah kembali setelah restart | Hapus override `WARUNG_PASSWORD` dari konfigurasi server jika ingin memakai password yang diubah melalui aplikasi. |
| Diminta login terus-menerus | Izinkan cookie browser dan hindari mode privat. Untuk HTTP lokal, `COOKIE_SECURE` harus `false`; cookie secure hanya dikirim melalui HTTPS. |
| Terlalu banyak percobaan login | Tunggu sampai jendela pembatasan 15 menit berakhir, lalu coba lagi dengan password yang benar. |
| Data kosong setelah berpindah dari Go ke Docker | Docker memakai volume tersendiri, bukan folder `data/` lokal. Periksa lokasi database/volume sebelum menjalankan ulang atau memindahkan data. |

File `.env` digunakan oleh Docker Compose. Jika menjalankan aplikasi langsung dengan Go, tetapkan variabel melalui environment shell; aplikasi tidak membaca `.env` secara otomatis.

Referensi visual yang ditinjau: [Restaurant POS Dashboard UI Design](https://dribbble.com/shots/27321876-Restaurant-POS-Dashboard-UI-Design), untuk komposisi dashboard yang lapang dan ringkas; implementasi memakai identitas hijau sendiri.

HTMX menggunakan lisensi Zero-Clause BSD, https://github.com/bigskysoftware/htmx/blob/v2.0.4/LICENSE. Driver SQLite menggunakan lisensi MIT dalam modul go-sqlite3.
