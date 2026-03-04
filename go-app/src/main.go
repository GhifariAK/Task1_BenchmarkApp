package main // Main package aplikasi

// Declares this file as part of the main package.

import (
	"fmt"      // Untuk output ke console
	"log"      // Untuk logging error/info
	"net/http" // Untuk HTTP server

	"github.com/gorilla/mux" // Router HTTP dari Gorilla
)

func main() {
	// Fungsi utama, entry point aplikasi
	InitDB() // Inisialisasi koneksi database

	r := mux.NewRouter() // Membuat router baru

	// Endpoint untuk proses CSV (CPU-bound)
	r.HandleFunc("/csv/process", ProcessCSVCPUBound).Methods("GET")

	// Endpoint untuk proses JSON (CPU-bound)
	r.HandleFunc("/json/process", ProcessJSONHeavy).Methods("POST")

	// Endpoint untuk laporan DB + file I/O (IO-bound)
	r.HandleFunc("/reports/complex-io", ReportIOHandler).Methods("GET")

	fmt.Println("Server running at :9000")     // Info server berjalan
	log.Fatal(http.ListenAndServe(":9000", r)) // Mulai server, fatal jika error
}
