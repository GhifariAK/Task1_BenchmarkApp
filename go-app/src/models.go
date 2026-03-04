package main // Main package aplikasi

// User model untuk operasi database
type User struct {
	ID   int    `json:"id"`   // ID user, tipe integer
	Name string `json:"name"` // Nama user, tipe string
	Age  int    `json:"age"`  // Umur user, tipe integer
}

// CSVUser model untuk operasi CSV
type CSVUser struct {
	ID     int    `json:"id"`     // ID user, tipe integer
	Name   string `json:"name"`   // Nama user, tipe string
	Age    int    `json:"age"`    // Umur user, tipe integer
	Email  string `json:"email"`  // Email user, tipe string
	City   string `json:"city"`   // Kota user, tipe string
	Status string `json:"status"` // Status user, tipe string
}

// JSONPayload untuk operasi JSON (CPU bound)
type JSONPayload struct {
	Array1 []map[string]interface{} `json:"array1"` // Array pertama, slice of map
	Array2 []map[string]interface{} `json:"array2"` // Array kedua, slice of map
}

// interface tipe interface{} digunakan agar elemen map bisa menyimpan nilai dengan tipe data apapun (int, string, float, dsb).
