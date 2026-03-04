##
# Modul handler untuk endpoint /csv/process
#
# Fitur utama:
# - Membaca file CSV besar secara streaming (hemat memori)
# - Filter data berdasarkan query param city dan status
# - Hitung statistik dasar (min, max, avg umur, distribusi kota/status)
# - Simulasi beban CPU per baris (hashing berulang)
# - Ambil top N user dengan umur tertinggi
# - Catat waktu detail tiap proses (open file, statistik, CPU, sort, total)
# - Response JSON lengkap statistik dan timing
#
# Semua komentar penjelasan di bawah ini menggunakan Bahasa Indonesia, per baris.

defmodule ElixirService.CsvHandler do
  # Fungsi bantu untuk parsing parameter integer dari query string
  # params: map parameter, key: nama param, default: nilai default jika tidak ada/invalid
  defp parse_int_param(params, key, default) do
    # Ambil nilai param dari map
    case Map.get(params, key) do
      nil ->
        # Jika tidak ada, pakai default
        default

      value ->
        # Coba parse ke integer
        case Integer.parse(to_string(value)) do
          {int, ""} when int > 0 -> int
          _ -> default
        end
    end
  end

  # Fungsi bantu: konversi ke integer, return nil jika gagal
  defp to_int(value) do
    case Integer.parse(to_string(value)) do
      {int, ""} -> int
      _ -> nil
    end
  end

  # Simulasi beban CPU: hashing berulang pada payload, hasil akhirnya digest (mirip Go)
  # payload: string yang di-hash, cpu_work_iterations: jumlah iterasi, digest: nilai awal digest
  defp run_cpu_work(payload, cpu_work_iterations, digest) do
    # Ulangi hashing sebanyak cpu_work_iterations
    Enum.reduce(1..cpu_work_iterations, digest, fn _, acc ->
      # Hash SHA256
      hash = :crypto.hash(:sha256, payload)
      # Ambil 64 bit pertama dari hash
      <<chunk::unsigned-little-64, _::binary>> = hash
      # XOR hasil hash ke digest
      Bitwise.bxor(acc, chunk)
    end)
  end

  # Tambahkan user ke top N umur tertinggi (pakai min-heap)
  # top_set: set gb_sets, top_count: jumlah top N, age: umur user, row: data user, unique_id: id unik
  defp add_top_item(top_set, top_count, age, row, unique_id) do
    if top_count <= 0 do
      # Jika top_count <= 0, return set apa adanya
      top_set
    else
      # Bentuk item tuple (age, unique_id, row)
      item = {age, unique_id, row}

      if :gb_sets.size(top_set) < top_count do
        # Jika set belum penuh, langsung tambah
        :gb_sets.add(item, top_set)
      else
        # Jika sudah penuh, cek apakah age lebih besar dari min
        min_item = :gb_sets.smallest(top_set)
        {min_age, _, _} = min_item

        if age > min_age do
          # Jika lebih besar, hapus min lalu tambah item baru
          :gb_sets.add(item, :gb_sets.delete(min_item, top_set))
        else
          # Jika tidak, set tetap
          top_set
        end
      end
    end
  end

  @moduledoc false

  alias ElixirService.Http
  import Plug.Conn
  alias NimbleCSV.RFC4180, as: CSV

  # Handler utama untuk endpoint /csv/process
  # Komentar inline menjelaskan setiap langkah proses, identik dengan Go
  # Handler utama untuk endpoint /csv/process
  # Semua langkah diberi komentar detail per baris
  def process_csv_cpu_bound(conn) do
    # Catat waktu mulai handler
    # Catat waktu mulai handler (ms)
    start = System.monotonic_time(:millisecond)

    # Ambil parameter filter dari query string
    # Ambil parameter filter dari query string
    city_filter = conn.params["city"] || ""
    status_filter = conn.params["status"] || ""
    # Default 200 iterasi CPU per baris
    cpu_work_iterations = parse_int_param(conn.params, "work", 200)
    # Default top N
    top_count = parse_int_param(conn.params, "top", 50)

    # Catat waktu mulai buka file (ms)
    open_file_start = System.monotonic_time(:millisecond)

    # Buka file CSV
    # case File.open("data/csv/large_users.csv", [:read]) do

    # test pake file kecil bisa
    case File.open("data/csv/large_users.csv", [:read]) do
      {:ok, io} ->
        # Hitung waktu buka file
        open_file_elapsed = System.monotonic_time(:millisecond) - open_file_start
        # 1. Baca CSV secara streaming supaya hemat memori
        stream =
          io
          # Baca per baris
          |> IO.stream(:line)
          # Parse CSV
          |> CSV.parse_stream()
          # Lewati header
          |> Stream.drop(1)

        # Catat waktu mulai proses statistik
        stat_start = System.monotonic_time(:millisecond)
        # 2. Proses setiap baris: filter, statistik, CPU, topN
        # Reduce: proses setiap baris CSV
        {rows_scanned, rows_matched, age_total, age_min, age_max, city_counts, status_counts,
         cpu_digest, top_set, cpu_time_total} =
          Enum.reduce(stream, {0, 0, 0, 9_999_999, 0, %{}, %{}, 0, :gb_sets.empty(), 0}, fn row,
                                                                                            {scanned,
                                                                                             matched,
                                                                                             total_age,
                                                                                             min_age,
                                                                                             max_age,
                                                                                             cities,
                                                                                             statuses,
                                                                                             digest,
                                                                                             top,
                                                                                             cpu_acc} ->
            case row do
              [name, age_text, email, city, status | _] ->
                # Hitung baris dibaca
                scanned = scanned + 1
                # Konversi umur ke integer
                age = to_int(age_text)
                # Filter berdasarkan city dan status
                if age && (city_filter == "" || city == city_filter) &&
                     (status_filter == "" || status == status_filter) do
                  # Jika lolos filter, proses statistik
                  matched = matched + 1
                  total_age = total_age + age
                  # Update distribusi kota
                  cities = Map.update(cities, city, 1, &(&1 + 1))
                  # Update distribusi status
                  statuses = Map.update(statuses, status, 1, &(&1 + 1))
                  # Update min/max umur
                  min_age = if age < min_age, do: age, else: min_age
                  max_age = if age > max_age, do: age, else: max_age

                  # Siapkan payload untuk CPU work
                  payload = "#{name}|#{email}|#{city}|#{status}|#{age}"
                  # Catat waktu mulai CPU work (us)
                  cpu_start = System.monotonic_time(:microsecond)
                  # Simulasi beban CPU
                  digest = run_cpu_work(payload, cpu_work_iterations, digest)
                  # Hitung waktu CPU work (us)
                  cpu_time = System.monotonic_time(:microsecond) - cpu_start

                  # Bentuk data user
                  row_data = %{
                    "id" => matched,
                    "name" => name,
                    "age" => age,
                    "email" => email,
                    "city" => city,
                    "status" => status
                  }

                  # 4. Ambil top N umur tertinggi (pakai min-heap)
                  top = add_top_item(top, top_count, age, row_data, matched)

                  # Return state baru
                  {scanned, matched, total_age, min_age, max_age, cities, statuses, digest, top,
                   cpu_acc + cpu_time}
                else
                  # Jika tidak lolos filter, state tetap
                  {scanned, matched, total_age, min_age, max_age, cities, statuses, digest, top,
                   cpu_acc}
                end

              _ ->
                # Jika baris tidak valid, state tetap
                {scanned, matched, total_age, min_age, max_age, cities, statuses, digest, top,
                 cpu_acc}
            end
          end)

        # Hitung waktu proses statistik
        stat_elapsed = System.monotonic_time(:millisecond) - stat_start
        # Tutup file
        File.close(io)

        # 5. Ambil top N umur tertinggi, lalu urutkan sebelum response
        topN_sort_start = System.monotonic_time(:millisecond)

        # Ubah set ke list, urutkan descending
        top_results =
          top_set
          |> :gb_sets.to_list()
          |> Enum.reverse()
          |> Enum.map(fn {_age, _id, row} -> row end)

        # Hitung waktu sort topN
        topN_sort_elapsed = System.monotonic_time(:millisecond) - topN_sort_start

        # Hitung waktu total handler
        elapsed = System.monotonic_time(:millisecond) - start

        # Hitung statistik umur
        {avg_age, min_age, max_age} =
          if rows_matched > 0 do
            {div(age_total, rows_matched), age_min, age_max}
          else
            {0, 0, 0}
          end

        # Bangun hasil response identik dengan Go
        response = %{
          # Jumlah baris dibaca
          "scanned_records" => rows_scanned,
          # Jumlah baris lolos filter
          "filtered_records" => rows_matched,
          # Rata-rata umur
          "avg_age" => avg_age,
          # Umur minimum
          "min_age" => min_age,
          # Umur maksimum
          "max_age" => max_age,
          # Map kota
          "cities" => city_counts,
          # Map status
          "statuses" => status_counts,
          # Iterasi CPU
          "cpu_work" => cpu_work_iterations,
          # Digest CPU
          "cpu_digest" => cpu_digest,
          # Top N user
          "top" => top_results,
          # Timing detail sesuai urutan proses
          "time_openfile_ms" => open_file_elapsed,
          "time_stat_ms" => stat_elapsed,
          "time_cpu_per_row_total_us" => cpu_time_total,
          "time_topN_sort_ms" => topN_sort_elapsed,
          "time_total_ms" => elapsed
        }

        # Kirim response JSON
        Http.send_json(conn, 200, response)

      {:error, _} ->
        # Jika gagal buka file, return error
        send_resp(conn, 500, "Failed to read CSV")
    end
  end
end
