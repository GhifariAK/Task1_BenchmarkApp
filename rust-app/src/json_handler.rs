// json_handler.rs - Handler proses JSON berat

use actix_web::{web, HttpResponse}; // Import fitur utama Actix Web: web, HttpResponse
use serde_json::{json, Value}; // Import JSON dan tipe data dinamis
use std::collections::{HashMap, HashSet}; // Import HashMap dan HashSet untuk manipulasi data
use std::time::Instant; // Import Instant untuk pengukuran waktu eksekusi

use crate::models::JSONPayload; // Import struct JSONPayload dari models.rs

// prosess yang dilakuin di handller ini
// Decode payload JSON (array1, array2).
// Compare ID untuk cari yang match.
// Merge data by ID.
// catat statistik per bucket.
// Kerja CPU tambahan berdasarkan cpu_rounds dan cpu_inner.

pub async fn process_json_heavy(
    query: web::Query<HashMap<String, String>>, // Query string dari URL
    payload: web::Json<JSONPayload>,            // Payload JSON dari body request
) -> HttpResponse {
    let start = Instant::now(); // Catat waktu mulai eksekusi

    let window_size = parse_int_query(&query, "window", 1000); // Ambil parameter window (default 1000)
    let cpu_rounds = parse_int_query(&query, "cpu_rounds", 25); // Ambil parameter cpu_rounds (default 25)
    let cpu_inner = parse_int_query(&query, "cpu_inner", 6); // Ambil parameter cpu_inner (default 6)

    let left_items = &payload.array1; // Ambil array1 dari payload
    let right_items = &payload.array2; // Ambil array2 dari payload

    // --- Proses compare ID antar array ---
    let compare_start = Instant::now(); // Catat waktu mulai pencocokan
    let mut right_id_set: HashSet<String> = HashSet::new(); // Set untuk ID di array2
    for item in right_items {
        // Loop setiap item di array2
        if let Some(id) = item.get("id") {
            // Jika ada field id
            right_id_set.insert(value_to_string(id)); // Masukkan ID ke set
        }
    }

    let mut matched_ids: Vec<String> = Vec::new(); // List ID yang match
    for item in left_items {
        // Loop setiap item di array1
        if let Some(id) = item.get("id") {
            // Jika ada field id
            let id_str = value_to_string(id); // Konversi id ke string
            if right_id_set.contains(&id_str) {
                // Jika id ada di set array2
                matched_ids.push(id_str); // Simpan ID yang match
            }
        }
    }
    let compare_elapsed = compare_start.elapsed().as_millis(); // Waktu proses pencocokan

    // --- Proses merge array berdasarkan ID  ---
    let merge_start = Instant::now(); // Catat waktu mulai merge
    let mut merged_by_id: HashMap<String, Value> = HashMap::new(); // HashMap untuk merge item
    for item in left_items {
        // Loop array1
        if let Some(id) = item.get("id") {
            // Jika ada field id
            merged_by_id.insert(value_to_string(id), item.clone()); // Masukkan item dari array1
        }
    }
    for item in right_items {
        // Loop array2
        if let Some(id) = item.get("id") {
            // Jika ada field id
            let id_str = value_to_string(id); // Konversi id ke string
            if !merged_by_id.contains_key(&id_str) {
                // Jika belum ada di hasil merge
                merged_by_id.insert(id_str, item.clone()); // Tambahkan item dari array2
            }
        }
    }
    let merged_items: Vec<Value> = merged_by_id.into_values().collect(); // Gabungkan hasil merge ke vector
    let merge_elapsed = merge_start.elapsed().as_millis(); // Waktu proses merge

    // --- Proses agregasi statistik per window bucket ---
    let window_start = Instant::now(); // Catat waktu mulai agregasi
    let mut bucket_stats: HashMap<i32, WindowAgg> = HashMap::new(); // HashMap untuk statistik per bucket
    for item in &merged_items {
        // Loop hasil merge
        let id = parse_int_value(item.get("id")); // Ambil id sebagai integer
        let bucket = if id > 0 { (id - 1) / window_size } else { 0 }; // Tentukan bucket berdasarkan id
        let entry = bucket_stats.entry(bucket).or_insert(WindowAgg {
            count: 0,     // Inisialisasi count
            total_age: 0, // Inisialisasi total_age
            min_age: 999, // Inisialisasi min_age
            max_age: 0,   // Inisialisasi max_age
        });

        entry.count += 1; // Tambah count
        let age = parse_int_value(item.get("age")); // Ambil umur
        entry.total_age += age; // Tambah total_age
        if age < entry.min_age {
            // Update min_age jika perlu
            entry.min_age = age;
        }
        if age > entry.max_age {
            // Update max_age jika perlu
            entry.max_age = age;
        }
    }
    let window_elapsed = window_start.elapsed().as_millis(); // Waktu proses agregasi

    // --- Simulasi CPU bound loop berat ---
    let cpu_start = Instant::now(); // Catat waktu mulai CPU bound
    let mut cpu_result = 0u64; // Inisialisasi hasil CPU
    for _ in 0..cpu_rounds {
        // Loop cpu_rounds
        for i in 0..cpu_inner {
            // Loop cpu_inner
            cpu_result = cpu_result.wrapping_add((i * 31) as u64 ^ 0xDEADBEEF); // Simulasi kerja CPU berat
        }
    }
    let cpu_elapsed = cpu_start.elapsed().as_millis(); // Waktu proses CPU bound

    // --- Bangun response JSON ---
    let response = json!({
        "array1_count": left_items.len(),
        "array2_count": right_items.len(),
        "cpu_checksum": cpu_result,
        "cpu_inner": cpu_inner,
        "cpu_rounds": cpu_rounds,
        "matched_count": matched_ids.len(),
        "merged_count": merged_items.len(),
        "operation": "heavy",
        "time_compare_ms": compare_elapsed,
        "time_cpu_ms": cpu_elapsed,
        "time_merge_ms": merge_elapsed,
        "time_total_ms": start.elapsed().as_millis(),
        "time_window_ms": window_elapsed,
        "window_size": window_size,
    });

    HttpResponse::Ok().json(response) // Kirim response JSON ke client
}

// Helper parsing query string ke integer
fn parse_int_query(query: &HashMap<String, String>, key: &str, default_value: i32) -> i32 {
    match query.get(key).and_then(|v| v.parse::<i32>().ok()) {
        // Ambil dan parse value dari query
        Some(val) if val > 0 => val, // Jika ada dan > 0, pakai value
        _ => default_value,          // Jika tidak ada, pakai default
    }
}

// Helper parsing value ke integer
fn parse_int_value(val: Option<&Value>) -> i32 {
    val.and_then(|v| v.as_i64()).unwrap_or(0) as i32 // Parse value ke i32, default 0
}

// Helper konversi value ke string
fn value_to_string(val: &Value) -> String {
    match val {
        Value::String(s) => s.clone(),     // Jika value string, return string
        Value::Number(n) => n.to_string(), // Jika value number, return string
        _ => String::new(),                // Jika lain, return string kosong
    }
}

// Struct agregasi statistik per window bucket
#[derive(Debug, serde::Serialize)]
struct WindowAgg {
    count: i32,     // Jumlah item di bucket
    total_age: i32, // Total umur di bucket
    min_age: i32,   // Umur minimum di bucket
    max_age: i32,   // Umur maksimum di bucket
}
