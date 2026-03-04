package main // Main package untuk aplikasi

import (
	"database/sql" // Library untuk operasi database
	"fmt"          // Library untuk format string
	"log"          // Library untuk logging
	"os"           // Library untuk akses environment variable

	_ "github.com/go-sql-driver/mysql" // Driver MySQL
	"github.com/joho/godotenv"         // Library untuk load file .env
)

var DB *sql.DB // Variabel global untuk koneksi database

// InitDB menginisialisasi koneksi database
func InitDB() {
	// Load file .env ke environment
	err := godotenv.Load()
	if err != nil {
		log.Println("Warning: .env file not found, using default values") // Jika .env tidak ditemukan, tampilkan warning
	}

	// Baca environment variable untuk konfigurasi database
	user := getEnv("DB_USER", "root")            // Username database
	pass := getEnv("DB_PASS", "root")            // Password database
	host := getEnv("DB_HOST", "127.0.0.1")       // Host database
	port := getEnv("DB_PORT", "3306")            // Port database
	dbname := getEnv("DB_NAME", "processing_db") // Nama database

	// Buat Data Source Name (DSN) untuk koneksi MySQL
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true", user, pass, host, port, dbname)

	// Buka koneksi database
	DB, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err) // Fatal jika gagal koneksi
	}

	// Ping database untuk memastikan koneksi berhasil
	err = DB.Ping()
	if err != nil {
		log.Fatal(err) // Fatal jika gagal ping
	}

	// EnsureSchema tidak dipanggil, diasumsikan schema sudah ada

	// Konfigurasi connection pool
	DB.SetMaxOpenConns(25)   // Maksimal koneksi terbuka
	DB.SetMaxIdleConns(5)    // Maksimal koneksi idle
	DB.SetConnMaxLifetime(0) // Tidak ada batas waktu koneksi

	log.Println("MySQL connected") // Log jika koneksi berhasil
}

// getEnv mengambil environment variable, jika kosong pakai default
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key) // Ambil value dari environment
	if value == "" {
		return defaultValue // Jika kosong, pakai default
	}
	return value // Jika ada, pakai value dari environment
}
