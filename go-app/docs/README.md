# Dokumentasi Service

Dokumen ini menjelaskan endpoint utama, parameter, serta mekanisme beban CPU dan I/O yang dipakai untuk membuat proses lebih berat.

## Ringkasan Endpoint

- `GET /csv/process`
  - Proses CSV secara berat (lihat parameter di handler terkait).
- `POST /json/process`
  - Memproses JSON payload dengan beberapa fase (compare, merge, window).
  - Fokus pada beban CPU (tanpa I/O delay).
- `GET /reports/complex-io`
  - Menjalankan rangkaian query DB kompleks.
  - Mendukung pengulangan query dan I/O delay berbasis file.

Catatan: Nama path mengikuti routing di `main.go`.

## I/O Delay (File-Based)

Untuk memastikan proses lebih I/O-bound, service bisa dipaksa membaca file berulang-ulang sampai jumlah putaran minimal tercapai.

Parameter terkait:

- `io_file` (default beda per handler)
  - File acuan yang dibaca berulang.
  - Pilihan: `array1`, `array2`, `json_payload`, `large_users`, `banyak_user`.
- `io_rounds` (default: `20` untuk DB complex)
  - Jumlah loop minimum membaca file yang dipilih oleh `io_file`.
  - Semakin besar nilainya, semakin banyak operasi baca file yang dilakukan.
  - Cocok untuk menaikkan beban I/O disk tanpa mengubah query DB.

Respons akan menyertakan metrik berikut:

- `io_bytes`: total bytes yang dibaca.
- `io_loops`: jumlah loop baca file.
- `io_elapsed_ms`: waktu aktual untuk I/O delay.

## JSON Heavy (CPU Bound)

Endpoint: `POST /json/process`

Query params:

- `window` (default: `1000`) -> ukuran bucket untuk agregasi.
- `cpu_rounds` (default: `25`) -> jumlah putaran kerja CPU.
- `cpu_inner` (default: `6`) -> pengulangan tambahan di tiap round.
- Penjelasan:
  - `cpu_rounds` menentukan berapa kali blok kerja CPU utama dijalankan.
  - `cpu_inner` menambah loop di dalam setiap round, sehingga total kerja menjadi lebih berat.
  - Semakin besar nilainya, waktu proses makin lama dan penggunaan CPU meningkat.

Ringkasan proses:

1. Decode JSON payload (`array1` dan `array2`).
2. Compare ID untuk cari yang match.
3. Merge data by ID.
4. Window aggregation (min, max, avg age per bucket).
5. Tambahan kerja CPU berat sesuai parameter.

Contoh:

- `POST /json/process?cpu_rounds=25&cpu_inner=6`

## DB Complex I/O

Endpoint: `GET /reports/complex-io`

Query params:

- `limit` (default: `10`) -> batas hasil.
- `min_orders` (default: `3`) -> filter minimal order.
- `category` (opsional) -> filter kategori produk.
- `io_file`, `io_rounds` -> lihat bagian I/O delay.
- `db_rounds` (default: `2`) -> ulang rangkaian query DB.
  - Setiap round menjalankan 4 query (top customers, revenue by city, product performance, retention).
  - Semakin besar nilainya, semakin banyak query DB yang dieksekusi.

Rangkaian query:

1. Top customer berdasarkan total spend.
2. Revenue per city.
3. Performa produk (opsional filter kategori).
4. Retention-style per user.

Contoh:

- `GET /reports/complex-io?io_file=large_users&io_rounds=20&db_rounds=2`

## Saran Penggunaan di Postman

- Naikkan `io_rounds` bila perlu workload ekstra walau file kecil.
- Naikkan `db_rounds` bila ingin I/O DB lebih berat.
- Untuk JSON, naikkan `cpu_rounds` dan `cpu_inner` untuk beban CPU.
