// main.rs - File utama aplikasi Rust microservice
use actix_web::{middleware, web, App, HttpServer}; // Import Actix Web: middleware, routing, server
use sqlx::mysql::MySqlPool; // Import MySQL connection pool dari SQLx
use std::env; // Import modul environment untuk baca env var

mod csv_handler; // Deklarasi modul handler CSV
mod db_complex_handler; // Deklarasi modul handler DB dan I/O kompleks
mod io_delay; // Deklarasi modul simulasi delay I/O
mod json_handler; // Deklarasi modul handler JSON
mod models; // Deklarasi modul model data

use csv_handler::process_csv_cpu_bound; // Import fungsi handler proses CSV
use db_complex_handler::report_complex_io; // Import fungsi handler laporan DB/I/O
use json_handler::process_json_heavy; // Import fungsi handler proses JSON

pub struct AppState {
    // Struct global untuk menyimpan pool database
    db: MySqlPool, // Field pool koneksi database MySQL
}

#[actix_web::main] // Macro untuk menjalankan Actix Web secara async
async fn main() -> std::io::Result<()> {
    // Fungsi utama aplikasi, return Result
    if dotenvy::dotenv().is_err() {
        // Load .env file, jika gagal tampilkan warning
        eprintln!("Warning: .env file not found, using default values"); // Cetak warning jika .env tidak ada
    }

    let user = get_env("DB_USER", "root"); // Ambil user DB dari env, default root
    let pass = get_env("DB_PASS", "root"); // Ambil password DB dari env, default root
    let host = get_env("DB_HOST", "127.0.0.1"); // Ambil host DB dari env, default localhost
    let port = get_env("DB_PORT", "3306"); // Ambil port DB dari env, default 3306
    let dbname = get_env("DB_NAME", "processing_db"); // Ambil nama DB dari env, default processing_db

    let database_url = format!("mysql://{}:{}@{}:{}/{}", user, pass, host, port, dbname); // Buat string koneksi DB

    let pool = MySqlPool::connect(&database_url) // Koneksi ke database MySQL
        .await // Tunggu async
        .expect("Failed to connect to database"); // Jika gagal, panic

    println!("MySQL connected..."); // Cetak status koneksi DB

    let app_state = web::Data::new(AppState { db: pool }); // Bungkus pool ke AppState, untuk sharing state

    println!("Server running at :9000..."); // Cetak status server

    HttpServer::new(move || {
        // Inisialisasi server Actix Web
        App::new() // Buat instance aplikasi Actix
            .app_data(app_state.clone()) // Register AppState ke aplikasi
            .wrap(middleware::Logger::default()) // Aktifkan logger middleware
            .app_data(web::JsonConfig::default().limit(1024 * 1024 * 1024)) // Limit payload JSON 50MB
            .route("/csv/process", web::get().to(process_csv_cpu_bound)) // Endpoint GET untuk proses CSV
            .route("/json/process", web::post().to(process_json_heavy)) // Endpoint POST untuk proses JSON
            .route("/reports/complex-io", web::get().to(report_complex_io)) // Endpoint GET untuk laporan DB/I/O
    })
    .bind("0.0.0.0:9000")? // Bind ke port 9000, return error jika gagal
    .run() // Jalankan server
    .await // Tunggu async
}

fn get_env(key: &str, default_value: &str) -> String {
    // Helper function untuk ambil env var dengan fallback default
    env::var(key).unwrap_or_else(|_| default_value.to_string()) // Jika env var tidak ada, pakai default
}
