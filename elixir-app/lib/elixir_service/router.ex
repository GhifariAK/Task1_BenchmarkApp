##
# Routing utama aplikasi
# - Mapping endpoint ke handler yang sesuai
# - Parsing request dan response standar

# Routing utama aplikasi Elixir (mirip mux.Router di Go)
# - Mapping endpoint HTTP ke handler/module yang sesuai
# - Parsing request body dan query param
# - Menentukan response jika endpoint tidak ditemukan
defmodule ElixirService.Router do
  @moduledoc false

  # Aktifkan Plug.Router (dasar routing HTTP di Elixir)
  use Plug.Router

  # Import handler untuk setiap endpoint
  # Handler untuk /csv/process
  alias ElixirService.CsvHandler
  # Handler untuk /reports/complex-io
  alias ElixirService.DbComplexHandler
  # Handler untuk /json/process
  alias ElixirService.JsonHandler

  # Plug :match wajib, untuk mencocokkan request ke route
  plug(:match)

  # Plug parser: otomatis parsing JSON dan urlencoded body
  plug(Plug.Parsers,
    # Mendukung JSON dan form
    parsers: [:json, :urlencoded],
    # Hanya proses jika content-type cocok
    pass: ["application/json"],
    # Pakai Jason untuk decode JSON
    json_decoder: Jason,
    # Set limit jadi 1 GB (Default cuma 8MB)
    length: 10_000_000_000,
    # TAMBAHAN WAJIB (Biar upload gak putus di tengah jalan)
    read_timeout: 3_600_000
  )

  # Plug :dispatch wajib, untuk menjalankan handler sesuai route
  plug(:dispatch)

  # Endpoint GET /csv/process
  # - Proses file CSV besar (CPU bound)
  # - Handler: CsvHandler.process_csv_cpu_bound
  get "/csv/process" do
    CsvHandler.process_csv_cpu_bound(conn)
  end

  # Endpoint POST /json/process
  # - Proses payload JSON (CPU bound)
  # - Handler: JsonHandler.process_json_heavy
  post "/json/process" do
    JsonHandler.process_json_heavy(conn)
  end

  # Endpoint GET /reports/complex-io
  # - Proses gabungan query DB dan simulasi file I/O (IO bound)
  # - Handler: DbComplexHandler.report_complex_io
  get "/reports/complex-io" do
    DbComplexHandler.report_complex_io(conn, conn.params)
  end

  # Fallback: jika endpoint tidak ditemukan, return 404
  match _ do
    send_resp(conn, 404, "Not found")
  end
end
