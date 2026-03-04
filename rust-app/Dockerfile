# STAGE 1: Build
# PENTING: Gunakan 'slim-bookworm' tanpa angka.
# Ini akan otomatis download Rust versi PALING BARU (2026) yang support fitur edition2024.
FROM rust:slim-bookworm as builder

WORKDIR /usr/src/app

# Install library wajib buat OpenSSL (Solusi error pkg-config tadi)
RUN apt-get update && apt-get install -y pkg-config libssl-dev

COPY . .

# Build versi release
RUN cargo build --release

# STAGE 2: Run
FROM debian:bookworm-slim

WORKDIR /app

# Install library runtime biar aplikasi bisa jalan
RUN apt-get update && apt-get install -y libssl-dev ca-certificates && rm -rf /var/lib/apt/lists/*

# --- BAGIAN INI SUDAH SAYA PERBAIKI SESUAI CARGO.TOML KAMU ---
# Nama di Cargo.toml kamu adalah "rust-app", jadi file binary-nya bernama "rust-app".
# Bukan "rust_microservice"!
COPY --from=builder /usr/src/app/target/release/rust-app .

# Jalankan aplikasi yang namanya sudah benar
CMD ["./rust-app"]