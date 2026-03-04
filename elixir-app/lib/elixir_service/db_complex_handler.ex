##
# Modul handler untuk endpoint /reports/complex-io
#
# Fitur utama:
# - Simulasi I/O bound: baca file berulang (file dan jumlah loop bisa diatur)
# - Simulasi DB bound: jalankan 4 query kompleks ke database (top customer, revenue per kota, performa produk, retensi user)
# - Semua query diulang sesuai param db_rounds
# - Catat waktu detail tiap proses (I/O, query 1-4, total)
# - Response JSON lengkap hasil query, statistik I/O, dan timing
#
# Semua komentar penjelasan di bawah ini menggunakan Bahasa Indonesia, per baris.

# Testnya ganti round db sama io roundnya ke kecil

defmodule ElixirService.DbComplexHandler do
  # Fungsi bantu: format datetime ke string ISO8601
  defp format_datetime(nil), do: nil
  defp format_datetime(%NaiveDateTime{} = dt), do: NaiveDateTime.to_iso8601(dt)
  defp format_datetime(%DateTime{} = dt), do: DateTime.to_iso8601(dt)
  defp format_datetime(val), do: to_string(val)

  # Fungsi bantu: parsing parameter integer dari query string
  # params: map parameter, key: nama param, default: nilai default jika tidak ada/invalid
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

  @moduledoc false

  alias ElixirService.DB
  alias ElixirService.Http
  alias ElixirService.IODelay
  import Plug.Conn

  # Handler utama untuk endpoint /reports/complex-io
  # Semua langkah diberi komentar detail per baris
  def report_complex_io(conn, params) do
    IO.inspect("[Elixir] Masuk handler report_complex_io", label: "DEBUG")

    # Catat waktu mulai handler (ms)
    start_time = System.monotonic_time(:millisecond)

    # Ambil parameter dari query string
    max_results = parse_int_param(params, "limit", 10)
    min_orders = parse_int_param(params, "min_orders", 3)
    category_filter = Map.get(params, "category", "")
    min_duration_ms = 0
    io_rounds = parse_int_param(params, "io_rounds", 20)
    db_rounds = parse_int_param(params, "db_rounds", 2)

    # Tentukan file untuk simulasi I/O
    io_file_key =
      if Map.get(params, "io_file", "") == "", do: "large_users", else: Map.get(params, "io_file")

    # Catat waktu mulai I/O
    io_start = System.monotonic_time(:millisecond)

    # Simulasi I/O bound: baca file berulang
    case IODelay.run(min_duration_ms, io_file_key, io_rounds) do
      {:ok, io_stats} ->
        IO.inspect(io_stats, label: "DEBUG io_stats setelah IODelay.run")
        # Hitung waktu I/O
        io_elapsed = System.monotonic_time(:millisecond) - io_start

        # Simulasi DB bound: jalankan 4 query kompleks, diulang db_rounds kali
        db_result =
          Enum.reduce_while(1..db_rounds, {[], [], [], [], 0, 0, 0, 0}, fn round,
                                                                           {_top_customers,
                                                                            _revenue_by_city,
                                                                            _product_performance,
                                                                            _retention, time_top,
                                                                            time_city,
                                                                            time_product,
                                                                            time_retention} ->
            IO.inspect(round, label: "DEBUG DB round ke")
            # Catat waktu mulai query top customer
            step_start = System.monotonic_time(:millisecond)
            IO.inspect("Mulai query 1: top customers", label: "DEBUG DB")

            case DB.query(
                   "SELECT u.id, u.name, COUNT(o.id) AS order_count, SUM(o.total_amount) AS total_spend \
                        FROM users u JOIN orders o ON o.user_id = u.id \
                        GROUP BY u.id, u.name ORDER BY total_spend DESC LIMIT ?",
                   [max_results]
                 ) do
              {:ok, result} ->
                IO.inspect(result, label: "DEBUG DB hasil query 1")
                top_customers = Http.rows_to_maps(result)
                time_top = time_top + (System.monotonic_time(:millisecond) - step_start)

                step_start = System.monotonic_time(:millisecond)
                IO.inspect("Mulai query 2: revenue by city", label: "DEBUG DB")

                case DB.query(
                       "SELECT c.name AS city, COUNT(o.id) AS orders, SUM(o.total_amount) AS revenue \
                       FROM orders o JOIN users u ON u.id = o.user_id \
                       JOIN user_profiles up ON up.user_id = u.id \
                       JOIN cities c ON c.id = up.city_id \
                       GROUP BY c.name ORDER BY revenue DESC"
                     ) do
                  {:ok, result} ->
                    IO.inspect(result, label: "DEBUG DB hasil query 2")
                    revenue_by_city = Http.rows_to_maps(result)
                    time_city = time_city + (System.monotonic_time(:millisecond) - step_start)

                    step_start = System.monotonic_time(:millisecond)
                    IO.inspect("Mulai query 3: product performance", label: "DEBUG DB")

                    {sql, args} =
                      if category_filter != "" do
                        {
                          "SELECT p.id, p.name, p.category, SUM(oi.qty) AS total_qty, SUM(oi.qty * oi.unit_price) AS revenue " <>
                            "FROM order_items oi JOIN products p ON p.id = oi.product_id " <>
                            "WHERE p.category = ? GROUP BY p.id, p.name, p.category ORDER BY revenue DESC LIMIT ?",
                          [category_filter, max_results]
                        }
                      else
                        {
                          "SELECT p.id, p.name, p.category, SUM(oi.qty) AS total_qty, SUM(oi.qty * oi.unit_price) AS revenue " <>
                            "FROM order_items oi JOIN products p ON p.id = oi.product_id " <>
                            "GROUP BY p.id, p.name, p.category ORDER BY revenue DESC LIMIT ?",
                          [max_results]
                        }
                      end

                    case DB.query(sql, args) do
                      {:ok, result} ->
                        IO.inspect(result, label: "DEBUG DB hasil query 3")
                        product_performance = Http.rows_to_maps(result)

                        time_product =
                          time_product + (System.monotonic_time(:millisecond) - step_start)

                        step_start = System.monotonic_time(:millisecond)
                        IO.inspect("Mulai query 4: user retention", label: "DEBUG DB")

                        case DB.query(
                               "SELECT u.id, u.name, COUNT(o.id) AS order_count, " <>
                                 "MAX(o.order_date) AS last_order, AVG(o.total_amount) AS avg_order " <>
                                 "FROM users u JOIN orders o ON o.user_id = u.id " <>
                                 "GROUP BY u.id, u.name HAVING order_count >= ? ORDER BY last_order DESC",
                               [min_orders]
                             ) do
                          {:ok, result} ->
                            IO.inspect(result, label: "DEBUG DB hasil query 4")

                            retention =
                              result
                              |> Http.rows_to_maps()
                              |> Enum.map(fn row ->
                                Map.update(row, "last_order", nil, &format_datetime/1)
                              end)

                            time_retention =
                              time_retention + (System.monotonic_time(:millisecond) - step_start)

                            {:cont,
                             {top_customers, revenue_by_city, product_performance, retention,
                              time_top, time_city, time_product, time_retention}}

                          {:error, _} ->
                            IO.inspect("Query 4 gagal", label: "DEBUG DB")
                            {:halt, {:error, "user retention query failed"}}
                        end

                      {:error, _} ->
                        IO.inspect("Query 3 gagal", label: "DEBUG DB")
                        {:halt, {:error, "product performance query failed"}}
                    end

                  {:error, _} ->
                    IO.inspect("Query 2 gagal", label: "DEBUG DB")
                    {:halt, {:error, "revenue by city query failed"}}
                end

              {:error, _} ->
                IO.inspect("Query 1 gagal", label: "DEBUG DB")
                {:halt, {:error, "top customers query failed"}}
            end

            # end case DB.query top_customers
          end)

        # end Enum.reduce_while

        # Proses hasil query DB
        IO.inspect(db_result, label: "DEBUG db_result setelah reduce_while")

        case db_result do
          {:error, message} ->
            # Jika ada error di salah satu query, return error
            send_resp(conn, 500, message)

          {top_customers, revenue_by_city, product_performance, retention, time_top, time_city,
           time_product, time_retention} ->
            # Bangun response JSON lengkap
            response = %{
              "params" => %{
                "limit" => max_results,
                "min_orders" => min_orders,
                "category" => category_filter
              },
              "io_file" => io_file_key,
              "io_bytes" => io_stats.bytes_read,
              "io_loops" => io_stats.loops,
              "io_elapsed_ms" => io_elapsed,
              "io_rounds" => io_rounds,
              "db_rounds" => db_rounds,
              "top_customers" => top_customers,
              "revenue_by_city" => revenue_by_city,
              "product_performance" => product_performance,
              "user_retention" => retention,
              "time_top_ms" => time_top,
              "time_city_ms" => time_city,
              "time_product_ms" => time_product,
              "time_retention_ms" => time_retention,
              "time_total_ms" => System.monotonic_time(:millisecond) - start_time
            }

            # Kirim response JSON
            IO.inspect(response, label: "DEBUG response sebelum send_json")
            Http.send_json(conn, 200, response)
        end

      {:error, _} ->
        # Jika gagal I/O, return error
        send_resp(conn, 500, "io delay failed")
    end
  end

  # end case IODelay.run
end

# end case DB.query top_customers

# end Enum.reduce_while
