##
# Utility koneksi dan query ke database (MySQL, via MyXQL), MyXQL merupakan driver
# - Menyediakan fungsi query, query!, dan transaction
defmodule ElixirService.DB do
  @moduledoc false

  def start_link(_opts) do
    hostname = System.get_env("DB_HOST") || "127.0.0.1"
    username = System.get_env("DB_USER") || "root"
    password = System.get_env("DB_PASS") || "root"
    database = System.get_env("DB_NAME") || "processing_db"
    port = System.get_env("DB_PORT") || "3306"

    MyXQL.start_link(
      name: __MODULE__,
      hostname: hostname,
      username: username,
      password: password,
      database: database,
      port: String.to_integer(port),
      pool_size: 10,
      # Tambahan: Timeout koneksi awal (biar gak panik kalau DB belum ready)
      timeout: 60_000
    )
  end

  def query(sql, params \\ []) do
    MyXQL.query(__MODULE__, sql, params, timeout: :infinity)
  end

  def query!(sql, params \\ []) do
    MyXQL.query!(__MODULE__, sql, params, timeout: :infinity)
  end

  def transaction(fun) do
    MyXQL.transaction(__MODULE__, fn conn -> fun.(conn) end, timeout: :infinity)
  end
end
