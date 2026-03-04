## Handler untuk endpoint /json/process
## -------------------------------------
## - Menerima payload JSON (dua array objek)
## - Bandingkan ID antar array, cari yang match
## - Merge data berdasarkan ID (prioritas array1)
## - Agregasi statistik per bucket (window)
## - Simulasi beban CPU (loop dan operasi berat)
## - Catat waktu detail tiap proses (compare, merge, window, CPU, total)
## - Response JSON berisi statistik dan timing lengkap

# Test json pendek
# {
#     "array1": [{"id":1,"name":"User-1","age":19}],
#     "array2": [{"id":200001,"name":"User-200001","age":39}]
# }

defmodule ElixirService.JsonHandler do
  @moduledoc false

  # Alias supaya bisa pakai 'Http' langsung tanpa harus tulis 'ElixirService.Http' setiap kali
  alias ElixirService.Http

  def process_json_heavy(conn) do
    # Mulai stopwatch total waktu proses (untuk mengukur durasi seluruh proses)
    start = System.monotonic_time(:millisecond)

    # Ambil parameter window dari query string, default 1000 jika tidak ada
    window_size = parse_int_param(conn.params, "window", 1000)
    # Ambil parameter cpu_rounds dari query string, default 25 jika tidak ada
    cpu_rounds = parse_int_param(conn.params, "cpu_rounds", 25)
    # Ambil parameter cpu_inner dari query string, default 6 jika tidak ada
    cpu_inner = parse_int_param(conn.params, "cpu_inner", 6)

    # Ambil array1 dari body JSON, jika tidak ada pakai list kosong
    array1 = conn.body_params["array1"] || []
    # Ambil array2 dari body JSON, jika tidak ada pakai list kosong
    array2 = conn.body_params["array2"] || []

    # Mulai stopwatch untuk proses pencocokan ID
    compare_start = System.monotonic_time(:millisecond)

    # Buat set ID dari array2 untuk pencocokan cepat (agar lookup O(1))
    right_id_set =
      Enum.reduce(array2, MapSet.new(), fn item, acc ->
        # Ambil field "id" dari setiap item array2
        case Map.get(item, "id") do
          # Jika tidak ada id, skip
          nil -> acc
          # Masukkan id ke set setelah diubah ke string
          id -> MapSet.put(acc, to_string_value(id))
        end
      end)

    # Cari ID yang match di array1 dan array2
    matched_ids =
      Enum.reduce(array1, [], fn item, acc ->
        # Ambil field "id" dari setiap item array1
        case Map.get(item, "id") do
          # Jika tidak ada id, skip
          nil ->
            acc

          id ->
            # Ubah id ke string
            id_str = to_string_value(id)
            # Jika id ada di right_id_set, tambahkan ke hasil
            if MapSet.member?(right_id_set, id_str), do: [id_str | acc], else: acc
        end
      end)
      # Balik urutan agar sesuai urutan array1
      |> Enum.reverse()

    # Hitung waktu proses pencocokan ID
    compare_elapsed = System.monotonic_time(:millisecond) - compare_start

    # Mulai stopwatch untuk proses merge
    merge_start = System.monotonic_time(:millisecond)

    # Buat map hasil merge dari array1:
    # - Key map adalah id (dalam bentuk string)
    # - Value adalah item aslinya
    # Tujuannya: membangun map unik berdasarkan id dari array1,
    # sehingga jika ada id yang sama, hanya item terakhir yang dipakai (sesuai urutan array1)
    # Map ini akan dipakai sebagai dasar merge, dan prioritas data dari array1
    merged_map =
      Enum.reduce(array1, %{}, fn item, acc ->
        # Ambil field "id" dari setiap item array1
        case Map.get(item, "id") do
          # Jika tidak ada id, skip item ini
          nil -> acc
          # Jika ada id, masukkan ke map dengan key id (string), value = item
          id -> Map.put(acc, to_string_value(id), item)
        end
      end)

    # Tambahkan item dari array2 yang id-nya belum ada di map hasil merge
    # Proses array2 untuk menambahkan item yang id-nya belum ada di hasil merge dari array1
    # Tujuannya agar semua id unik dari array1 dan array2 masuk ke hasil akhir (tanpa duplikat, prioritas array1)
    merged_map =
      Enum.reduce(array2, merged_map, fn item, acc ->
        # Ambil field "id" dari setiap item array2
        case Map.get(item, "id") do
          # Jika tidak ada id, skip item ini
          nil ->
            acc

          # Jika ada id, cek apakah id sudah ada di map hasil merge
          id ->
            # Ubah id ke string untuk key map
            id_str = to_string_value(id)
            # Jika id sudah ada (berasal dari array1), biarkan, jangan timpa
            # Jika id belum ada, tambahkan item ini ke map
            if Map.has_key?(acc, id_str), do: acc, else: Map.put(acc, id_str, item)
        end
      end)

    # Ambil semua item hasil merge dalam bentuk list
    merged_items = Map.values(merged_map)
    # Hitung waktu proses merge
    merge_elapsed = System.monotonic_time(:millisecond) - merge_start

    # Mulai stopwatch untuk proses windowing (bucket statistik)
    window_start = System.monotonic_time(:millisecond)

    # Agregasi statistik per bucket (window)
    bucket_stats =
      Enum.reduce(merged_items, %{}, fn item, acc ->
        # Ambil id dan tentukan bucket-nya
        id = parse_int_value(Map.get(item, "id"))
        bucket = if id > 0, do: div(id - 1, window_size), else: 0
        # Ambil statistik bucket saat ini, atau default jika belum ada
        stat = Map.get(acc, bucket, %{count: 0, total_age: 0, min_age: 999, max_age: 0})

        # Ambil umur (age) dari item
        age = parse_int_value(Map.get(item, "age"))

        # Update statistik bucket
        stat = %{
          count: stat.count + 1,
          total_age: stat.total_age + age,
          min_age: min(stat.min_age, age),
          max_age: max(stat.max_age, age)
        }

        # Simpan statistik bucket yang sudah diupdate
        Map.put(acc, bucket, stat)
      end)

    # Ubah hasil agregasi ke bentuk list dan urutkan berdasarkan nomor bucket
    window_list =
      bucket_stats
      |> Enum.map(fn {bucket, stat} ->
        # Hitung rata-rata umur di bucket
        avg = if stat.count > 0, do: div(stat.total_age, stat.count), else: 0
        # Hitung id awal dan akhir untuk bucket ini
        start_id = bucket * window_size + 1
        end_id = (bucket + 1) * window_size

        # Susun hasil statistik bucket dalam bentuk map
        %{
          "bucket" => bucket,
          "start_id" => start_id,
          "end_id" => end_id,
          "count" => stat.count,
          "min_age" => stat.min_age,
          "max_age" => stat.max_age,
          "avg_age" => avg
        }
      end)
      # Urutkan berdasarkan nomor bucket
      |> Enum.sort_by(& &1["bucket"])

    # Hitung waktu proses windowing
    window_elapsed = System.monotonic_time(:millisecond) - window_start

    # Mulai stopwatch untuk simulasi CPU heavy
    cpu_start = System.monotonic_time(:millisecond)
    # Jalankan simulasi beban CPU berat
    cpu_checksum = run_cpu_heavy_rounds(merged_items, matched_ids, cpu_rounds, cpu_inner)
    # Hitung waktu proses CPU heavy
    cpu_elapsed = System.monotonic_time(:millisecond) - cpu_start

    # Susun hasil akhir response dalam bentuk map
    result = %{
      # Nama operasi
      "operation" => "heavy",
      # Jumlah item array1
      "array1_count" => length(array1),
      # Jumlah item array2
      "array2_count" => length(array2),
      # Jumlah id yang match
      "matched_count" => length(matched_ids),
      # Jumlah item hasil merge
      "merged_count" => length(merged_items),
      # Ukuran window
      "window_size" => window_size,
      # Statistik per window
      "windows" => window_list,
      # Jumlah putaran CPU heavy
      "cpu_rounds" => cpu_rounds,
      # Inner loop CPU heavy
      "cpu_inner" => cpu_inner,
      # Checksum hasil CPU heavy
      "cpu_checksum" => cpu_checksum,
      # Waktu CPU heavy (ms)
      "time_cpu_ms" => cpu_elapsed,
      # Waktu compare (ms)
      "time_compare_ms" => compare_elapsed,
      # Waktu merge (ms)
      "time_merge_ms" => merge_elapsed,
      # Waktu windowing (ms)
      "time_window_ms" => window_elapsed,
      # Total waktu proses (ms)
      "time_total_ms" => System.monotonic_time(:millisecond) - start
    }

    # Kirim response JSON ke client dengan status 200
    Http.send_json(conn, 200, result)
  end

  # Helper untuk parsing parameter integer dari query, dengan default
  defp parse_int_param(params, key, default) do
    case Map.get(params, key) do
      nil ->
        default

      value ->
        case Integer.parse(to_string(value)) do
          {int, ""} when int > 0 -> int
          _ -> default
        end
    end
  end

  # Helper untuk parsing nilai integer dari berbagai tipe
  defp parse_int_value(v) do
    cond do
      is_integer(v) ->
        v

      is_float(v) ->
        trunc(v)

      is_binary(v) ->
        case Integer.parse(v) do
          {int, _} -> int
          _ -> 0
        end

      true ->
        0
    end
  end

  # Helper untuk konversi ke string (ID, dsb)
  defp to_string_value(v) do
    cond do
      is_binary(v) -> v
      is_integer(v) -> Integer.to_string(v)
      # :erlang adalah modul bawaan Erlang (runtime Elixir),
      # dipakai di sini untuk konversi float ke string tanpa desimal
      is_float(v) -> :erlang.float_to_binary(v, decimals: 0)
      true -> inspect(v)
    end
  end

  # Fungsi pembantu untuk menjalankan simulasi beban CPU berat (loop)
  # - Jika rounds <= 0, langsung return 0 (tidak ada simulasi)
  # - Jika rounds > 0, panggil do_cpu_heavy untuk menjalankan simulasi CPU heavy
  # Tujuan fungsi ini sebagai guard/penjaga agar tidak perlu menjalankan loop jika tidak diminta,
  # dan sebagai delegator ke fungsi utama simulasi CPU heavy
  defp run_cpu_heavy_rounds(items, matched_ids, rounds, inner) do
    if rounds <= 0, do: 0, else: do_cpu_heavy(items, matched_ids, rounds, inner)
  end

  # Proses utama simulasi CPU heavy:
  # - Membuat array "work" dari semua item hasil merge,
  #   setiap elemen diubah jadi angka hasil kombinasi id dan age (id * 31 + age * 17)
  #   Tujuannya agar data lebih "acak" dan berat untuk diproses di loop berikutnya
  # - Setelah array "work" terbentuk, lanjut ke loop simulasi CPU heavy (do_cpu_heavy_loop)
  # - matched_ids, rounds, inner: parameter untuk loop simulasi
  defp do_cpu_heavy(items, matched_ids, rounds, inner) do
    # Transformasi setiap item menjadi angka unik berbasis id dan age
    work =
      Enum.map(items, fn item ->
        # Ambil id item
        id = parse_int_value(Map.get(item, "id"))
        # Ambil age item
        age = parse_int_value(Map.get(item, "age"))
        # Kombinasi id dan age untuk variasi data
        id * 31 + age * 17
      end)

    # Jalankan loop simulasi CPU heavy dengan data "work" yang sudah diolah
    do_cpu_heavy_loop(work, matched_ids, rounds, inner, 0)
  end

  # Loop utama simulasi CPU heavy
  # Ada 2 versi (function head) untuk do_cpu_heavy_loop:
  # 1. Base case: jika rounds == 0, langsung return checksum (rekursi berhenti)
  defp do_cpu_heavy_loop(_work, _matched_ids, 0, _inner, checksum), do: checksum

  # 2. Recursive case: jika rounds > 0, lakukan proses loop dan rekursi ke rounds berikutnya
  defp do_cpu_heavy_loop(work, matched_ids, rounds, inner, checksum) do
    # Variabel checksum akan diupdate setiap putaran inner loop
    checksum =
      Enum.reduce(0..(inner - 1), checksum, fn repeat, acc ->
        # Bagian 1: XOR dan akumulasi checksum dari matched_ids
        acc =
          Enum.reduce(Enum.with_index(matched_ids), acc, fn {id_str, i}, acc2 ->
            # Bitwise.bxor: operasi XOR bitwise antara acc2 * konstanta dan panjang id_str + index + rounds + repeat
            Bitwise.bxor(
              # Perbanyak variasi bit
              acc2 * 1_099_511_628_211,
              # Tambahkan variasi dari id, index, rounds, repeat
              String.length(id_str) + i + rounds + repeat + 1
            )
          end)

        # Bagian 2: Operasi berat pada work array
        acc =
          Enum.reduce(Enum.with_index(work), acc, fn {v, i}, acc2 ->
            # v diubah dengan operasi XOR dan perhitungan aritmatika agar lebih berat
            v = Bitwise.bxor(v * 33 + rounds * 7 + repeat * 5 + i, Bitwise.bsr(v, 3))
            # acc2 diupdate dengan hasil v dan index
            acc2 + v * 17 + i + repeat
          end)

        # Bagian 3: Sortir work array (hanya untuk menambah beban CPU, hasilnya tidak dipakai)
        Enum.sort(work)
        # Kembalikan acc hasil akumulasi
        acc
      end)

    # Rekursi: kurangi rounds, lanjut ke putaran berikutnya sampai rounds == 0
    do_cpu_heavy_loop(work, matched_ids, rounds - 1, inner, checksum)
  end
end
