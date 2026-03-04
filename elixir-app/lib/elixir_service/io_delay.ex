## Utility untuk simulasi delay I/O file
## -------------------------------------
## - Membaca file (csv/json) berulang kali sesuai parameter
## - Menghitung total byte yang dibaca, jumlah loop, dan waktu yang dihabiskan

defmodule ElixirService.IODelay do
  @moduledoc false

  # Fungsi utama untuk menjalankan simulasi delay I/O
  # - min_duration_ms: minimal waktu (ms) yang harus dicapai
  # - file_key: nama file (key) yang akan dibaca
  # - min_rounds: minimal jumlah loop baca file
  def run(min_duration_ms, file_key, min_rounds) do
    IO.inspect({min_duration_ms, file_key, min_rounds}, label: "DEBUG masuk IODelay.run")
    # Pastikan nilai minimal tidak negatif
    min_duration_ms = max(min_duration_ms, 0)
    min_rounds = max(min_rounds, 0)

    # Resolve file_key menjadi path file yang sebenarnya
    result =
      with {:ok, path} <- resolve_file(file_key) do
        # Catat waktu mulai
        start = System.monotonic_time(:millisecond)
        # Mulai loop baca file berulang kali
        do_loop(path, start, min_duration_ms, min_rounds, %{bytes_read: 0, loops: 0})
      end

    IO.inspect(result, label: "DEBUG keluar IODelay.run")
    result
  end

  # Mapping file_key ke path file di disk
  defp resolve_file(file_key) do
    case file_key do
      # File JSON array1
      "array1" -> {:ok, "data/json/array1.json"}
      # File JSON array2
      "array2" -> {:ok, "data/json/array2.json"}
      # File JSON payload
      "json_payload" -> {:ok, "data/json/json_payload.json"}
      # File CSV besar
      "large_users" -> {:ok, "data/csv/large_users.csv"}
      # File CSV banyak user
      "banyak_user" -> {:ok, "data/csv/Banyak_User.csv"}
      # Jika key tidak dikenali
      _ -> {:error, :unsupported}
    end
  end

  # Loop utama untuk membaca file berulang kali
  # - path: path file yang akan dibaca
  # - start: waktu mulai (ms)
  # - min_duration_ms: minimal waktu yang harus dicapai
  # - min_rounds: minimal jumlah loop
  # - acc: akumulator hasil (bytes_read, loops)
  defp do_loop(path, start, min_duration_ms, min_rounds, acc) do
    IO.inspect(%{elapsed: System.monotonic_time(:millisecond) - start, loops: acc.loops},
      label: "DEBUG masuk do_loop"
    )

    # Hitung waktu yang sudah berlalu
    elapsed = System.monotonic_time(:millisecond) - start

    # Jika waktu belum cukup atau loop belum cukup, lanjut baca file lagi
    if elapsed < min_duration_ms or acc.loops < min_rounds do
      case File.open(path, [:read, :binary]) do
        {:ok, io} ->
          # Baca seluruh isi file (binary) dan hitung total byte
          bytes = read_all(io, 0)
          File.close(io)
          # Rekursi: lanjut loop berikutnya, update bytes_read dan loops
          result =
            do_loop(path, start, min_duration_ms, min_rounds, %{
              acc
              | # Akumulasi byte yang dibaca
                bytes_read: acc.bytes_read + bytes,
                # Tambah jumlah loop
                loops: acc.loops + 1
            })

          IO.inspect(result, label: "DEBUG keluar do_loop (rekursi)")
          result

        {:error, reason} ->
          # Jika gagal buka file, return error
          {:error, reason}
      end
    else
      # Jika waktu dan loop sudah cukup, return hasil akhir (dengan waktu total)
      IO.inspect(acc, label: "DEBUG keluar do_loop (final)")
      {:ok, Map.put(acc, :elapsed_ms, elapsed)}
    end
  end

  # Fungsi rekursif untuk membaca seluruh isi file secara binary
  # - io: handle file
  # - total: akumulator byte yang sudah dibaca
  defp read_all(io, total) do
    # Baca 32KB per iterasi
    case IO.binread(io, 32 * 1024) do
      # Jika sudah EOF, return total byte
      :eof -> total
      # Jika error, return total byte
      {:error, _} -> total
      # Jika masih ada data, lanjut baca
      data -> read_all(io, total + byte_size(data))
    end
  end
end
