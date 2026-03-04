defmodule ElixirService.Http do
  # Utility HTTP untuk response JSON dan konversi hasil query DB ke map
  # - Fungsi send_json: mengirim response JSON dengan header dan status yang benar
  # - Fungsi normalize_value: konversi otomatis tipe data DB (Decimal, datetime) ke format JSON
  # - Fungsi rows_to_maps: mengubah hasil query DB (MyXQL.Result) ke list of map (mirip []map[string]interface{} di Go)
  #
  # Tujuan: supaya response API Elixir konsisten, mudah dibaca client, dan mirip Go (json.Marshal + w.Header)
  @moduledoc false

  # Import fungsi-fungsi manipulasi HTTP connection
  import Plug.Conn

  # Kirim response JSON ke client
  # - conn: Plug.Conn (koneksi HTTP)
  # - status: kode status HTTP (misal 200, 404)
  # - data: data Elixir (map/list) yang akan di-encode ke JSON
  def send_json(conn, status, data) do
    # Encode data ke JSON string (pretty print)
    body = Jason.encode!(data, pretty: true)

    conn
    # Set header Content-Type: application/json
    |> put_resp_content_type("application/json")
    # Kirim response dengan status dan body JSON
    |> send_resp(status, body)
  end

  # Normalisasi value hasil query DB agar bisa di-encode ke JSON
  # - Decimal -> float
  # - NaiveDateTime -> ISO8601 string
  # - Lainnya: return value asli
  def normalize_value(value) do
    cond do
      # Konversi Decimal ke float
      is_struct(value, Decimal) -> Decimal.to_float(value)
      # Konversi datetime ke string
      match?(%NaiveDateTime{}, value) -> NaiveDateTime.to_iso8601(value)
      # Return value asli jika tidak perlu konversi
      true -> value
    end
  end

  # Ubah hasil query DB (MyXQL.Result) ke list of map (key-value)
  # - columns: list nama kolom
  # - rows: list data per baris
  # - Setiap value dinormalisasi agar aman untuk JSON
  def rows_to_maps(%MyXQL.Result{columns: columns, rows: rows}) do
    Enum.map(rows, fn row ->
      columns
      # Gabungkan nama kolom dan value
      |> Enum.zip(row)
      # Normalisasi value
      |> Enum.map(fn {key, value} -> {key, normalize_value(value)} end)
      # Ubah ke map
      |> Map.new()
    end)
  end
end
