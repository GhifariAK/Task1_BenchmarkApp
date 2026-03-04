use actix_web::{web, HttpResponse}; // Import framework web Actix
use csv::Reader; // Import pembaca CSV
use serde_json::json; // Import macro json untuk response
use sha2::{Digest, Sha256}; // Import fungsi hash SHA256
use std::cmp::Reverse; // Import Reverse untuk membalik urutan (Min-Heap)
use std::collections::{BinaryHeap, HashMap}; // Import struktur data Heap dan Map
use std::fs::File; // Import operasi file
use std::time::Instant; // Import untuk ukur waktu eksekusi

use crate::models::CSVUser; // Import struct model user

#[derive(Clone, Debug)] // Auto-implement fitur duplikasi (Clone) dan log (Debug)
struct CsvTopItem {
    age: i32,     // Umur sebagai prioritas urutan heap
    row: CSVUser, // Data lengkap user
}

// 4 blok impl di bawah ini wajib ada supaya CsvTopItem bisa diurutkan dalam BinaryHeap
impl PartialEq for CsvTopItem {
    fn eq(&self, other: &Self) -> bool {
        self.age == other.age
    } // Bandingkan kesamaan umur
}
impl Eq for CsvTopItem {} // Penanda bahwa perbandingan bersifat absolut
impl PartialOrd for CsvTopItem {
    fn partial_cmp(&self, other: &Self) -> Option<std::cmp::Ordering> {
        Some(self.cmp(other))
    } // Fungsi pembanding
}
impl Ord for CsvTopItem {
    fn cmp(&self, other: &Self) -> std::cmp::Ordering {
        self.age.cmp(&other.age)
    } // Aturan urutan (berdasarkan umur)
}

pub async fn process_csv_cpu_bound(query: web::Query<HashMap<String, String>>) -> HttpResponse {
    let start = Instant::now(); // Mulai timer utama

    // Ambil param dari URL, kasih nilai default kalau kosong
    let city_filter = query.get("city").cloned().unwrap_or_default();
    let status_filter = query.get("status").cloned().unwrap_or_default();

    let mut cpu_work_iterations = 200; // Default iterasi hash CPU
    if let Some(v) = query.get("work") {
        if let Ok(n) = v.parse::<usize>() {
            if n > 0 {
                cpu_work_iterations = n;
            }
        } // Timpa jika ada param 'work' valid
    }

    let mut top_count = 50; // Default limit top N
    if let Some(v) = query.get("top") {
        if let Ok(n) = v.parse::<usize>() {
            if n > 0 {
                top_count = n;
            }
        } // Timpa jika ada param 'top' valid
    }

    // --- 1. Buka file CSV ---
    let open_file_start = Instant::now();
    let file = match File::open("/app/data/csv/large_users.csv") {
        // Coba buka file
        Ok(f) => f, // Sukses buka, simpan ke 'file'
        Err(e) => return HttpResponse::InternalServerError().json(json!({"error": e.to_string()})), // Gagal, return 500
    };
    let time_openfile_ms = open_file_start.elapsed().as_millis(); // Catat waktu buka file

    // --- 2. Iterasi CSV kosong (Tanpa proses) ---
    let parse_csv_start = Instant::now();
    if let Ok(file_parse) = File::open("/app/data/csv/large_users.csv") {
        let mut reader = Reader::from_reader(file_parse); // Buka stream CSV
        let _ = reader.records().next(); // Lewati baris header
        for result in reader.records() {
            let _ = result.ok();
        } // Looping kosong untuk benchmark kecepatan baca I/O murni
    }
    let time_parse_csv_ms = parse_csv_start.elapsed().as_millis(); // Catat waktu iterasi kosong

    // --- 3. Proses CSV Utama ---
    let mut reader = Reader::from_reader(file); // Buka CSV pakai file handle pertama tadi
    let _ = reader.records().next(); // Lewati header

    let mut rows_scanned = 0; // Counter total baris
    let mut rows_matched = 0; // Counter baris lolos filter
    let mut age_total = 0; // Total umur untuk cari rata-rata
    let mut age_min = i32::MAX; // Set min awal ke nilai paling mentok (maks integer)
    let mut age_max = 0; // Set max awal ke 0
    let mut city_count: HashMap<String, i32> = HashMap::new(); // Map untuk grup kota
    let mut status_count: HashMap<String, i32> = HashMap::new(); // Map untuk grup status
    let mut cpu_digest: u64 = 0; // Hasil akhir komputasi CPU

    let mut min_heap: BinaryHeap<Reverse<CsvTopItem>> = BinaryHeap::new(); // Min-Heap untuk simpan top N

    // Timer spesifik per proses
    let mut time_stat_ms: u128 = 0;
    let mut time_cpu_per_row_total_us: u128 = 0;
    let mut time_top_n_heap_ns: u128 = 0;

    let loop_main_start = Instant::now(); // Mulai timer loop utama

    for result in reader.records() {
        if let Ok(record) = result {
            // Pastikan baris CSV sukses terbaca
            if record.len() < 5 {
                continue;
            } // Skip kalau jumlah kolom kurang dari 5
            rows_scanned += 1;

            let name = record.get(0).unwrap_or(""); // Ambil kolom nama (indeks 0)
            let age = match record.get(1).and_then(|v| v.parse::<i32>().ok()) {
                // Parsing umur ke angka integer
                Some(v) => v,     // Sukses parsing
                None => continue, // Gagal parsing, skip baris ini
            };
            let email = record.get(2).unwrap_or(""); // Ambil kolom email
            let city = record.get(3).unwrap_or(""); // Ambil kolom kota
            let status = record.get(4).unwrap_or(""); // Ambil kolom status

            if !city_filter.is_empty() && city != city_filter {
                continue;
            } // Filter kecocokan kota
            if !status_filter.is_empty() && status != status_filter {
                continue;
            } // Filter kecocokan status

            // Proses Statistik
            let stat_start = Instant::now();
            rows_matched += 1;
            age_total += age;
            *city_count.entry(city.to_string()).or_insert(0) += 1; // Increment counter kota (buat key kalau blm ada)
            *status_count.entry(status.to_string()).or_insert(0) += 1; // Increment counter status
            if age < age_min {
                age_min = age;
            } // Update nilai minimum umur
            if age > age_max {
                age_max = age;
            } // Update nilai maksimum umur
            time_stat_ms += stat_start.elapsed().as_millis();

            // Proses Komputasi (CPU Bound)
            let cpu_start = Instant::now();
            let mut payload = format!("{}|{}|{}|{}|{}", name, email, city, status, age); // Gabung string
            for _ in 0..cpu_work_iterations {
                let sum = Sha256::digest(payload.as_bytes()); // Hash string
                let chunk = u64::from_le_bytes(sum[..8].try_into().unwrap()); // Konversi 8 byte awal hash jadi u64
                cpu_digest ^= chunk; // Operasi XOR ke digest
                payload = format!("{:x}", cpu_digest); // Update payload untuk iterasi hash berikutnya
            }
            time_cpu_per_row_total_us += cpu_start.elapsed().as_micros();

            let item = CsvTopItem {
                age,
                row: CSVUser {
                    id: rows_matched,
                    name: name.to_string(),
                    age,
                    email: email.to_string(),
                    city: city.to_string(),
                    status: status.to_string(),
                },
            };

            // Proses masuk ke Min-Heap
            let heap_start = Instant::now();
            if min_heap.len() < top_count {
                min_heap.push(Reverse(item)); // Heap belum penuh, langsung masuk
            } else if let Some(mut min_item) = min_heap.peek_mut() {
                if min_item.0.age < age {
                    *min_item = Reverse(item);
                } // Ganti nilai terkecil kalau umur baru lebih besar
            }
            time_top_n_heap_ns += heap_start.elapsed().as_nanos();
        }
    }
    let time_loop_main_ms = loop_main_start.elapsed().as_nanos() as f64 / 1_000_000.0; // Total waktu loop diubah ke ms

    // --- 4. Sort Top N ---
    let top_n_sort_start = Instant::now();
    let mut top_results: Vec<CSVUser> = Vec::new(); // Siapkan array hasil
    while let Some(Reverse(item)) = min_heap.pop() {
        top_results.push(item.row);
    } // Pop semua isi heap ke array
    top_results.sort_by(|a, b| b.age.cmp(&a.age)); // Urutkan array dari besar ke kecil (descending)
    let time_top_n_sort_ms = top_n_sort_start.elapsed().as_millis();

    // Hitung rata-rata umur
    let (avg_age, min_age, max_age) = if rows_matched > 0 {
        (age_total / rows_matched as i32, age_min, age_max) // Casting ke i32 agar pembagian angka berjalan
    } else {
        (0, 0, 0) // Cegah error pembagian dengan nol
    };

    // --- 5. Return JSON ---
    let before_json = Instant::now();
    let mut response = json!({ // Bangun object JSON
        "scanned_records": rows_scanned,
        "filtered_records": rows_matched,
        "avg_age": avg_age,
        "min_age": min_age,
        "max_age": max_age,
        "cities": city_count,
        "statuses": status_count,
        "cpu_digest": cpu_digest,
        "top": top_results,
        "time_openfile_ms": time_openfile_ms as i64,
        "time_parse_csv_ms": time_parse_csv_ms as i64,
        "time_stat_ms": time_stat_ms as f64,
        "time_cpu_per_row_total_ms": time_cpu_per_row_total_us as f64 / 1000.0, // Ubah dari microsecond ke millisecond
        "time_loop_main_ms": time_loop_main_ms,
        "time_topN_heap_ms": time_top_n_heap_ns as f64 / 1_000_000.0, // Ubah dari nanosecond ke millisecond
        "time_topN_sort_ms": time_top_n_sort_ms as i64,
    });

    let time_json_serialize_ms = before_json.elapsed().as_millis();
    let elapsed = start.elapsed();

    // Tambahkan metrik waktu total eksekusi handler dan serialize JSON
    if let Some(obj) = response.as_object_mut() {
        obj.insert(
            "time_json_serialize_ms".to_string(),
            serde_json::json!(time_json_serialize_ms as i64),
        );
        obj.insert(
            "time_total_ms".to_string(),
            serde_json::json!(elapsed.as_millis() as i64),
        );
    }

    HttpResponse::Ok().json(response) // Return response ke klien dengan status 200 OK
}
