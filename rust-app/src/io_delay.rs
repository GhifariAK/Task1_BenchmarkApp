// io_delay.rs - Modul simulasi delay I/O file

use std::collections::HashMap; // Import HashMap untuk mapping key ke path file
use std::fs::File; // Import File untuk operasi file
use std::io::{self, Read}; // Import io dan Read untuk baca file dan error handling
use std::path::PathBuf; // Import PathBuf untuk representasi path file
use std::time::{Duration, Instant}; // Import Duration dan Instant untuk pengukuran waktu

#[derive(Debug, Clone, Copy)] // Derive trait Debug, Clone, Copy untuk struct
pub struct IoDelayResult {
    // Struct hasil simulasi delay I/O
    pub bytes_read: u64,   // Total byte yang dibaca
    pub loops: i32,        // Jumlah loop (putaran baca file)
    pub elapsed: Duration, // Lama waktu eksekusi
}

fn io_file_map() -> HashMap<&'static str, PathBuf> {
    // Fungsi mapping key file ke path file
    let mut map = HashMap::new(); // Inisialisasi HashMap kosong
    map.insert("array1", PathBuf::from("data/json/array1.json")); // Tambah mapping key array1 ke path
    map.insert("array2", PathBuf::from("data/json/array2.json")); // Tambah mapping key array2 ke path
    map.insert("json_payload", PathBuf::from("data/json/json_payload.json")); // Tambah mapping key json_payload ke path
    map.insert("large_users", PathBuf::from("data/csv/large_users.csv")); // Tambah mapping key large_users ke path
    map.insert("banyak_user", PathBuf::from("data/csv/Banyak_User.csv")); // Tambah mapping key banyak_user ke path
    map // Return HashMap hasil mapping
}

fn resolve_io_file(file_key: &str) -> Option<PathBuf> {
    // Fungsi resolve key ke path file
    io_file_map().get(file_key).cloned() // Ambil path dari HashMap, return Option
}

pub fn run_io_delay(file_key: &str, min_rounds: i32) -> io::Result<IoDelayResult> {
    // Fungsi utama simulasi delay I/O
    let mut result = IoDelayResult {
        // Inisialisasi struct hasil
        bytes_read: 0,                     // Set bytes_read ke 0
        loops: 0,                          // Set loops ke 0
        elapsed: Duration::from_millis(0), // Set elapsed ke 0
    };

    if min_rounds <= 0 {
        // Jika min_rounds <= 0
        return Ok(result); // Return hasil kosong
    }

    let path = resolve_io_file(file_key) // Resolve key ke path file
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidInput, "unsupported io_file"))?; // Error jika key tidak ditemukan

    let start = Instant::now(); // Catat waktu mulai
    let mut buffer = vec![0_u8; 32 * 1024]; // Buffer 32KB untuk baca file

    while result.loops < min_rounds {
        // Loop sebanyak min_rounds
        let mut file = File::open(&path)?; // Buka file
        loop {
            // Loop baca file sampai habis
            let n = file.read(&mut buffer)?; // Baca file ke buffer
            if n == 0 {
                // Jika sudah EOF
                break; // Keluar loop
            }
            result.bytes_read += n as u64; // Tambah bytes_read
        }
        result.loops += 1; // Tambah jumlah loop
    }

    result.elapsed = start.elapsed(); // Hitung waktu eksekusi
    Ok(result) // Return hasil simulasi
}
