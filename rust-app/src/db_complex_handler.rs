use actix_web::{web, HttpResponse}; // Import Actix Web: web dan response HTTP
use serde_json::json; // Import json untuk membangun response JSON
use sqlx::Row; // Import Row untuk akses hasil query SQL
use std::collections::HashMap; // Import HashMap untuk parsing query string dari URL
use std::time::{Duration, Instant}; // Import Duration dan Instant untuk pengukuran waktu
use tokio::task; // Import task untuk menjalankan blocking task async

use crate::{io_delay::run_io_delay, AppState}; // Import fungsi delay I/O dan state DB

// Yang dilakuin di handler ini
// Parse query params (limit, min_orders, category, io_file, io_rounds, db_rounds).
// Baca file berulang sesuai io_rounds (I/O bound).
// Ulang rangkaian query DB sesuai db_rounds
// Kembalikan hasil + timing.

pub async fn report_complex_io(
    query: web::Query<HashMap<String, String>>, // Query string dari URL
    state: web::Data<AppState>,                 // State aplikasi (pool DB)
) -> HttpResponse {
    let start_time = Instant::now(); // Catat waktu mulai request

    let max_results = parse_int_query(&query, "limit", 10); // Limit hasil query (default 10)
    let min_order_count = parse_int_query(&query, "min_orders", 3); // Minimum order (default 3)
    let category_filter = query.get("category").cloned().unwrap_or_default(); // Filter kategori produk

    let io_rounds = parse_int_query(&query, "io_rounds", 20); // Jumlah loop simulasi I/O file
    let db_rounds = parse_int_query(&query, "db_rounds", 2); // Jumlah loop query DB

    let mut io_file_key = query.get("io_file").cloned().unwrap_or_default(); // Key file I/O dari query
    if io_file_key.is_empty() {
        io_file_key = "large_users".to_string(); // Default file jika kosong
    }

    let io_file_key_for_run = io_file_key.clone(); // Clone key file untuk thread
    let io_start = Instant::now(); // Catat waktu mulai I/O
    let io_stats = match task::spawn_blocking(move || run_io_delay(&io_file_key_for_run, io_rounds))
        .await
    {
        Ok(Ok(stats)) => stats, // Sukses I/O, return stats
        Ok(Err(e)) => {
            eprintln!("io delay failed: {}", e); // Log error I/O
            return HttpResponse::InternalServerError().body("io delay failed"); // Return error response
        }
        Err(e) => {
            eprintln!("io delay join error: {}", e); // Log error join thread
            return HttpResponse::InternalServerError().body("io delay failed"); // Return error response
        }
    };
    let io_elapsed = io_start.elapsed(); // Hitung waktu I/O

    let mut top_customers: Vec<serde_json::Value> = Vec::new(); // Hasil query top customer
    let mut revenue_by_city: Vec<serde_json::Value> = Vec::new(); // Hasil query revenue by city
    let mut product_performance: Vec<serde_json::Value> = Vec::new(); // Hasil query product performance
    let mut retention: Vec<serde_json::Value> = Vec::new(); // Hasil query retention

    let mut top_elapsed_total = Duration::from_millis(0); // Timer query top customer
    let mut city_elapsed_total = Duration::from_millis(0); // Timer query revenue by city
    let mut product_elapsed_total = Duration::from_millis(0); // Timer query product performance
    let mut retention_elapsed_total = Duration::from_millis(0); // Timer query retention

    for _ in 0..db_rounds {
        // Loop query DB sebanyak db_rounds
        let step_start = Instant::now(); // Timer query
        let rows = match sqlx::query(
            // Query top customer
            "SELECT u.id, u.name, COUNT(o.id) AS order_count, SUM(o.total_amount) AS total_spend \
             FROM users u JOIN orders o ON o.user_id = u.id \
             GROUP BY u.id, u.name ORDER BY total_spend DESC LIMIT ?",
        )
        .bind(max_results) // Bind parameter limit
        .fetch_all(&state.db) // Eksekusi query ke database
        .await
        {
            Ok(rows) => rows, // Jika sukses, return rows
            Err(_) => {
                return HttpResponse::InternalServerError()
                    .json(json!({"error": "top customers query failed"})); // Return error response
            }
        };
        top_customers = Vec::new(); // Reset hasil top customer
        for row in rows {
            let user_id: i64 = row.try_get("id").unwrap_or_default(); // Ambil user id
            let name: String = row.try_get("name").unwrap_or_default(); // Ambil nama user
            let order_count: i64 = row.try_get("order_count").unwrap_or_default(); // Jumlah order
            let total_spend: f64 = row.try_get("total_spend").unwrap_or_default(); // Total belanja
            top_customers.push(json!({
                "user_id": user_id,
                "name": name,
                "order_count": order_count,
                "total_spend": total_spend
            }));
        }
        top_elapsed_total += step_start.elapsed(); // Tambah waktu query

        let step_start = Instant::now(); // Timer query revenue by city
        let rows = match sqlx::query(
            // Query revenue by city
            "SELECT c.name AS city, COUNT(o.id) AS orders, SUM(o.total_amount) AS revenue \
             FROM orders o JOIN users u ON u.id = o.user_id \
             JOIN user_profiles up ON up.user_id = u.id \
             JOIN cities c ON c.id = up.city_id \
             GROUP BY c.name ORDER BY revenue DESC",
        )
        .fetch_all(&state.db) // Eksekusi query ke database
        .await
        {
            Ok(rows) => rows, // Jika sukses, return rows
            Err(_) => {
                return HttpResponse::InternalServerError()
                    .json(json!({"error": "revenue by city query failed"})); // Return error response
            }
        };
        revenue_by_city = Vec::new(); // Reset hasil revenue by city
        for row in rows {
            let city: String = row.try_get("city").unwrap_or_default(); // Nama kota
            let orders: i64 = row.try_get("orders").unwrap_or_default(); // Jumlah order
            let revenue: f64 = row.try_get("revenue").unwrap_or_default(); // Total revenue
            revenue_by_city.push(json!({
                "city": city,
                "orders": orders,
                "revenue": revenue
            }));
        }
        city_elapsed_total += step_start.elapsed();

        let step_start = Instant::now(); // Timer query product performance
        let mut sql = String::from(
            // Query product performance
            "SELECT p.id, p.name, p.category, SUM(oi.qty) AS total_qty, \
             SUM(oi.qty * oi.unit_price) AS revenue \
             FROM order_items oi JOIN products p ON p.id = oi.product_id",
        );
        if !category_filter.is_empty() {
            sql.push_str(" WHERE p.category = ?"); // Filter kategori jika ada
        }
        sql.push_str(" GROUP BY p.id, p.name, p.category ORDER BY revenue DESC LIMIT ?");
        let mut query_builder = sqlx::query(&sql); // Build query
        if !category_filter.is_empty() {
            query_builder = query_builder.bind(&category_filter); // Bind kategori jika ada
        }
        query_builder = query_builder.bind(max_results); // Bind limit

        let rows = match query_builder.fetch_all(&state.db).await {
            Ok(rows) => rows, // Jika sukses, return rows
            Err(_) => {
                return HttpResponse::InternalServerError()
                    .json(json!({"error": "product performance query failed"}));
                // Return error response
            }
        };
        product_performance = Vec::new(); // Reset hasil product performance
        for row in rows {
            let product_id: i64 = row.try_get("id").unwrap_or_default(); // ID produk
            let name: String = row.try_get("name").unwrap_or_default(); // Nama produk
            let category: String = row.try_get("category").unwrap_or_default(); // Kategori produk
            let total_qty: i64 = row.try_get("total_qty").unwrap_or_default(); // Total qty
            let revenue: f64 = row.try_get("revenue").unwrap_or_default(); // Revenue produk
            product_performance.push(json!({
                "product_id": product_id,
                "name": name,
                "category": category,
                "total_qty": total_qty,
                "revenue": revenue
            }));
        }
        product_elapsed_total += step_start.elapsed();

        let step_start = Instant::now(); // Timer query retention
        let rows = match sqlx::query(
            // Query user retention (analisis user yang sering order, kapan terakhir order, dan rata-rata nilai order mereka.)
            "SELECT u.id, u.name, COUNT(o.id) AS order_count, \
             CONCAT(DATE_FORMAT(MAX(o.order_date), '%Y-%m-%dT%H:%i:%s'), 'Z') AS last_order, \
             AVG(o.total_amount) AS avg_order \
             FROM users u JOIN orders o ON o.user_id = u.id \
             GROUP BY u.id, u.name HAVING order_count >= ? \
             ORDER BY last_order DESC",
        )
        .bind(min_order_count) // Bind parameter minimum order
        .fetch_all(&state.db) // Eksekusi query ke database
        .await
        {
            Ok(rows) => rows, // Jika sukses, return rows
            Err(_) => {
                return HttpResponse::InternalServerError()
                    .json(json!({"error": "user retention query failed"})); // Return error response
            }
        };
        retention = Vec::new(); // Reset hasil retention
        for row in rows {
            let user_id: i64 = row.try_get("id").unwrap_or_default(); // ID user
            let name: String = row.try_get("name").unwrap_or_default(); // Nama user
            let order_count: i64 = row.try_get("order_count").unwrap_or_default(); // Jumlah order
            let last_order: String = row.try_get("last_order").unwrap_or_default(); // Tanggal order terakhir
            let avg_order: f64 = row.try_get("avg_order").unwrap_or_default(); // Rata-rata order
            retention.push(json!({
                "user_id": user_id,
                "name": name,
                "order_count": order_count,
                "last_order": last_order,
                "avg_order": avg_order
            }));
        }
        retention_elapsed_total += step_start.elapsed();
    }

    let response = json!({ // Bangun response JSON
        "params": {
            "limit": max_results, // Limit hasil query
            "min_orders": min_order_count, // Minimum order
            "category": category_filter // Filter kategori
        },
        "io_file": io_file_key, // Nama file I/O
        "io_bytes": io_stats.bytes_read, // Total bytes dibaca
        "io_loops": io_stats.loops, // Jumlah loop I/O
        "io_elapsed_ms": io_elapsed.as_millis(), // Waktu I/O
        "io_rounds": io_rounds, // Jumlah loop I/O
        "db_rounds": db_rounds, // Jumlah loop query DB
        "top_customers": top_customers, // Hasil top customer
        "revenue_by_city": revenue_by_city, // Hasil revenue by city
        "product_performance": product_performance, // Hasil product performance
        "user_retention": retention, // Hasil retention
        "time_top_ms": top_elapsed_total.as_millis(), // Waktu query top customer
        "time_city_ms": city_elapsed_total.as_millis(), // Waktu query revenue by city
        "time_product_ms": product_elapsed_total.as_millis(), // Waktu query product performance
        "time_retention_ms": retention_elapsed_total.as_millis(), // Waktu query retention
        "time_total_ms": start_time.elapsed().as_millis() // Total waktu eksekusi
    });

    HttpResponse::Ok().json(response) // Kirim response JSON ke client
}

fn parse_int_query(query: &HashMap<String, String>, key: &str, default_value: i32) -> i32 {
    // Helper parsing query string ke integer
    match query.get(key).and_then(|v| v.parse::<i32>().ok()) {
        Some(val) if val > 0 => val, // Jika ada dan > 0, pakai value
        _ => default_value,          // Jika tidak ada, pakai default
    }
}
