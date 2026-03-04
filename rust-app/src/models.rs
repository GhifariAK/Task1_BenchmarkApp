use serde::{Deserialize, Serialize}; // Import trait Serialize & Deserialize dari serde untuk serialisasi/deserialisasi data

#[derive(Debug, Clone, Serialize, Deserialize)] // Derive trait untuk debug, clone, serialisasi, deserialisasi
pub struct CSVUser {
    // Struct untuk data user dari CSV
    pub id: i32,        // ID user (angka)
    pub name: String,   // Nama user
    pub age: i32,       // Umur user
    pub email: String,  // Email user
    pub city: String,   // Kota user
    pub status: String, // Status user
}

#[derive(Debug, Serialize, Deserialize)] // Derive trait untuk debug, serialisasi, deserialisasi
pub struct JSONPayload {
    // Struct untuk payload JSON
    pub array1: Vec<serde_json::Value>, // Array pertama, data dinamis (bisa objek, angka, string, dsb)
    pub array2: Vec<serde_json::Value>, // Array kedua, sama seperti array1
}
