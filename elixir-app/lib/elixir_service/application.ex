## Titik masuk utama (entry point) untuk microservice Elixir
## ---------------------------------------------------------
## Modul ini adalah titik awal utama untuk microservice Elixir.
## Modul ini mengimplementasikan behaviour Application, yang wajib ada untuk aplikasi OTP (Open Telecom Platform) di Elixir.
## Saat aplikasi dijalankan (misal lewat `mix run --no-halt` atau sebagai release),
## fungsi `start/2` akan dipanggil untuk men-setup supervision tree dan menjalankan HTTP server.
##
## Di Elixir, tidak ada fungsi `main` seperti di Go. Siklus hidup aplikasi diatur oleh OTP,
## dan supervision tree memastikan aplikasi tahan error dan proses anak bisa otomatis direstart jika gagal.
##
## File ini mirip dengan `main.go` di Go, tapi mengikuti konvensi OTP Elixir.

defmodule ElixirService.Application do
  # Mengimplementasikan behaviour Application, sehingga modul ini jadi entry point aplikasi OTP.
  @moduledoc false

  use Application

  @impl true
  def start(_type, _args) do
    # Daftar proses anak yang akan disupervisi.
    # Di sini, kita menjalankan:
    # - ElixirService.DB: Untuk koneksi pool ke database (jika ada, mirip setup DB di Go)
    # - Plug.Cowboy HTTP server: Untuk menangani HTTP request di port yang ditentukan
    children = [
      # Menjalankan pool koneksi DB (MyXQL)
      %{
        id: ElixirService.DB,
        start: {ElixirService.DB, :start_link, [[]]},
        type: :worker,
        restart: :permanent,
        shutdown: 500
      },
      # Menjalankan HTTP server dengan Plug.Cowboy.
      {Plug.Cowboy,
       scheme: :http,
       plug: ElixirService.Router,
       options: [
         port: 9000,
         protocol_options: [
           # Set ke 1 jam (3.600.000 ms) atau 10 menit (600.000 ms)
           idle_timeout: 3_600_000,
           # Tambahan untuk jaga-jaga request lama
           request_timeout: 3_600_000
         ],
         transport_options: [
           num_acceptors: 10,
           socket_opts: [:inet6]
         ]
       ]}
    ]

    # Opsi supervisor:
    # - strategy: :one_for_one -> Kalau ada proses anak yang crash, hanya proses itu yang direstart.
    # - name: ElixirService.Supervisor -> Nama untuk proses supervisor.
    opts = [strategy: :one_for_one, name: ElixirService.Supervisor]

    # Menjalankan supervisor dan semua proses anak.
    # Inilah titik masuk utama untuk siklus hidup aplikasi.
    case Supervisor.start_link(children, opts) do
      {:ok, pid} ->
        IO.puts("#{DateTime.utc_now() |> DateTime.to_string()} MySQL connected")
        IO.puts("Server running at :9000")
        {:ok, pid}

      other ->
        other
    end
  end
end
