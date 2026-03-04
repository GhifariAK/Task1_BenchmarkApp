# STAGE 1: Build (Menggunakan image Golang resmi yang ringan)
FROM golang:1.25.6-alpine AS builder
WORKDIR /app

# Salin file identitas modul
COPY go.mod ./

# Jika kamu punya file go.sum, hilangkan tanda pagar di bawah:
COPY go.sum ./

RUN go mod download
COPY . .

# Build aplikasi dari dalam folder src
# Outputnya file bernama 'main'
RUN go build -o main ./src

# STAGE 2: Run (Image ringan untuk dijalankan)
FROM alpine:latest
WORKDIR /app

# Ambil hasil build dari stage 1
COPY --from=builder /app/main .

# Jalankan aplikasi
CMD ["./main"]
