# STAGE 1: Build
FROM elixir:alpine AS builder

# Set lingkungan ke produksi
ENV MIX_ENV=prod
WORKDIR /app

# Install git dan build-base supaya bisa compile library
RUN apk add --no-cache build-base git

# Install package manager Elixir
RUN mix local.hex --force && \
    mix local.rebar --force

# Salin file konfigurasi dependency
COPY mix.exs mix.lock ./
RUN mix deps.get --only prod

# Salin seluruh kode dan compile
COPY . .
RUN mix compile

# Buat release (aplikasi siap pakai)
RUN mix release

# STAGE 2: Run
FROM alpine:latest
# Elixir butuh beberapa library tambahan di OS-nya
RUN apk add --no-cache libstdc++ openssl ncurses-libs

WORKDIR /app

# Gunakan 'elixir_service' (underscore) karena di mix.exs namanya :elixir_service
COPY --from=builder /app/_build/prod/rel/elixir_service ./

# Jalankan aplikasi (pastikan ini juga pakai underscore)
CMD ["./bin/elixir_service", "start"]