# Flow Service

Diagram ini menggambarkan alur request ke service dan titik-titik proses utama.

```mermaid
flowchart TD
    A[Client / Postman] -->|HTTP Request| B[Router / main.go]
    B --> C{Pilih Endpoint}

    C -->|/json/process| D[JSON Handler]
    D --> D1[Decode JSON payload]
    D1 --> D2[Compare ID]
    D2 --> D3[Merge by ID]
    D3 --> D4[Window aggregation]
    D4 --> D5[CPU Heavy Rounds]
    D5 --> D6[Response JSON + timing]

    C -->|/reports/complex-io| E[DB + File IO Handler]
    E --> E1[Parse query params]
    E1 --> E2[I/O Delay: baca file berulang]
    E2 --> E3[DB Round loop]
    E3 --> E4[Query 1: Top customers]
    E3 --> E5[Query 2: Revenue by city]
    E3 --> E6[Query 3: Product performance]
    E3 --> E7[Query 4: User retention]
    E7 --> E8[Response JSON + timing]

    C -->|/csv/process| F[CSV Handler]
    F --> F1[Load CSV]
    F1 --> F2[Processing]
    F2 --> F3[Response JSON + timing]
```

Catatan:

- I/O delay dikontrol lewat `io_file` dan `io_rounds`.
- Beban DB bisa ditambah lewat `db_rounds` di endpoint DB complex.
- Beban CPU di JSON bisa ditambah lewat `cpu_rounds` dan `cpu_inner`.
