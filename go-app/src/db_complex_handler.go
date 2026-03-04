package main // Main package aplikasi

import (
	"encoding/json" // Untuk encode/decode JSON
	"fmt"           // Untuk format string
	"io"            // Untuk operasi I/O
	"net/http"      // Untuk HTTP handler
	"os"            // Untuk operasi file
	"path/filepath" // Untuk path file
	"strconv"       // Untuk konversi string ke int
	"time"          // Untuk pengukuran waktu
)

// Yang dilakuin di handler ini
// Parse query params (limit, min_orders, category, io_file, io_rounds, db_rounds).
// Baca file berulang sesuai io_rounds (I/O bound).
// Ulang rangkaian query DB sesuai db_rounds
// Kembalikan hasil + timing.

// ReportIOHandler menjalankan query DB dan simulasi file I/O dalam satu request (IO-bound).
func ReportIOHandler(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now() // Catat waktu mulai handler

	maxResults := 10 // Default limit hasil query
	if valueText := r.URL.Query().Get("limit"); valueText != "" {
		// Cek query param limit
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			maxResults = value // Override jika ada query param
		}
	}

	minOrderCount := 3 // Default minimum order
	if valueText := r.URL.Query().Get("min_orders"); valueText != "" {
		// Cek query param min_orders
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			minOrderCount = value // Override jika ada query param
		}
	}

	categoryFilter := r.URL.Query().Get("category") // Filter kategori produk

	minRounds := 20 // Default jumlah loop file I/O
	if valueText := r.URL.Query().Get("io_rounds"); valueText != "" {
		// Cek query param io_rounds
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			minRounds = value // Override jika ada query param
		}
	}

	dbRounds := 2 // Default jumlah loop query DB
	if valueText := r.URL.Query().Get("db_rounds"); valueText != "" {
		// Cek query param db_rounds
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			dbRounds = value // Override jika ada query param
		}
	}

	ioFileKey := r.URL.Query().Get("io_file") // Key file I/O
	if ioFileKey == "" {
		ioFileKey = "large_users" // Default file
	}
	ioStart := time.Now()                            // Catat waktu mulai I/O
	ioStats, err := runIODelay(ioFileKey, minRounds) // Simulasi file I/O
	if err != nil {
		http.Error(w, "io delay failed", 500) // Error jika gagal I/O
		return
	}
	ioElapsed := time.Since(ioStart) // Catat durasi I/O

	// Deklarasi slice hasil query
	var topCustomers []map[string]interface{}       // Hasil query top customer
	var revenueByCity []map[string]interface{}      // Hasil query revenue per kota
	var productPerformance []map[string]interface{} // Hasil query performance produk
	var retention []map[string]interface{}          // Hasil query retention user
	var topElapsedTotal time.Duration               // Total waktu query top customer
	var cityElapsedTotal time.Duration              // Total waktu query revenue kota
	var productElapsedTotal time.Duration           // Total waktu query produk
	var retentionElapsedTotal time.Duration         // Total waktu query retention

	for round := 1; round <= dbRounds; round++ {
		// Query 1: top customers by spend (ngambil user yang spennya paling banyak, jumlah order, total belanja)
		stepStart := time.Now() // Catat waktu mulai query
		rows, err := DB.Query(`
			SELECT u.id, u.name, COUNT(o.id) AS order_count, SUM(o.total_amount) AS total_spend
			FROM users u
			JOIN orders o ON o.user_id = u.id
			GROUP BY u.id, u.name
			ORDER BY total_spend DESC
			LIMIT ?`, maxResults)
		if err != nil {
			http.Error(w, "top customers query failed", 500) // Error jika query gagal
			return
		}
		topCustomers = topCustomers[:0] // Reset slice
		for rows.Next() {
			var userID int
			var userName string
			var orderCount int
			var totalSpend float64
			_ = rows.Scan(&userID, &userName, &orderCount, &totalSpend) // Scan hasil query
			topCustomers = append(topCustomers, map[string]interface{}{
				"user_id":     userID,
				"name":        userName,
				"order_count": orderCount,
				"total_spend": totalSpend,
			})
		}
		rows.Close()                             // Tutup rows
		topElapsedTotal += time.Since(stepStart) // Tambah durasi query

		// Query 2: revenue grouped by city (ini ngambil data revenue per kota dengan join ke tabel cities, users, user_profiles)
		stepStart = time.Now()
		rows, err = DB.Query(`
			SELECT c.name AS city, COUNT(o.id) AS orders, SUM(o.total_amount) AS revenue
			FROM orders o
			JOIN users u ON u.id = o.user_id
			JOIN user_profiles up ON up.user_id = u.id
			JOIN cities c ON c.id = up.city_id
			GROUP BY c.name
			ORDER BY revenue DESC`)
		if err != nil {
			http.Error(w, "revenue by city query failed", 500) // Error jika query gagal
			return
		}
		revenueByCity = revenueByCity[:0] // Reset slice
		for rows.Next() {
			var cityName string
			var orderTotal int
			var cityRevenue float64
			_ = rows.Scan(&cityName, &orderTotal, &cityRevenue) // Scan hasil query
			revenueByCity = append(revenueByCity, map[string]interface{}{
				"city":    cityName,
				"orders":  orderTotal,
				"revenue": cityRevenue,
			})
		}
		rows.Close()                              // Tutup rows
		cityElapsedTotal += time.Since(stepStart) // Tambah durasi query

		// Query 3: category filter (optional) product performance (ngambil data produk dengan total qty terjual dan revenue)
		stepStart = time.Now()
		productQuery := `
			SELECT p.id, p.name, p.category, SUM(oi.qty) AS total_qty, SUM(oi.qty * oi.unit_price) AS revenue
			FROM order_items oi
			JOIN products p ON p.id = oi.product_id`
		queryArgs := []interface{}{} // Argumen query
		if categoryFilter != "" {
			productQuery += " WHERE p.category = ?" // Tambah filter kategori
			queryArgs = append(queryArgs, categoryFilter)
		}
		productQuery += " GROUP BY p.id, p.name, p.category ORDER BY revenue DESC LIMIT ?"
		queryArgs = append(queryArgs, maxResults)

		rows, err = DB.Query(productQuery, queryArgs...) // Query produk
		if err != nil {
			http.Error(w, "product performance query failed", 500) // Error jika query gagal
			return
		}
		productPerformance = productPerformance[:0] // Reset slice
		for rows.Next() {
			var productID int
			var productName string
			var productCategory string
			var totalQty int
			var productRevenue float64
			_ = rows.Scan(&productID, &productName, &productCategory, &totalQty, &productRevenue) // Scan hasil query
			productPerformance = append(productPerformance, map[string]interface{}{
				"product_id": productID,
				"name":       productName,
				"category":   productCategory,
				"total_qty":  totalQty,
				"revenue":    productRevenue,
			})
		}
		rows.Close()                                 // Tutup rows
		productElapsedTotal += time.Since(stepStart) // Tambah durasi query

		// Query 4: Analisis Retensi User (High-Value Users).
		// Mengambil data user yang aktif (order >= minOrderCount) beserta statistik belanja mereka
		// (terakhir kapan, rata-rata habis berapa). Slice 'retention' di-reset (re-slice) agar hemat memori.
		stepStart = time.Now()
		rows, err = DB.Query(`
			SELECT u.id, u.name, COUNT(o.id) AS order_count,
				MAX(o.order_date) AS last_order,
				AVG(o.total_amount) AS avg_order
			FROM users u
			JOIN orders o ON o.user_id = u.id
			GROUP BY u.id, u.name
			HAVING order_count >= ?
			ORDER BY last_order DESC`, minOrderCount)
		if err != nil {
			http.Error(w, "user retention query failed", 500) // Error jika query gagal
			return
		}
		retention = retention[:0] // Reset slice
		for rows.Next() {
			var userID int
			var userName string
			var orderCount int
			var lastOrder time.Time
			var avgOrder float64
			_ = rows.Scan(&userID, &userName, &orderCount, &lastOrder, &avgOrder) // Scan hasil query
			retention = append(retention, map[string]interface{}{
				"user_id":     userID,
				"name":        userName,
				"order_count": orderCount,
				"last_order":  lastOrder.Format(time.RFC3339),
				"avg_order":   avgOrder,
			})
		}
		rows.Close()                                   // Tutup rows
		retentionElapsedTotal += time.Since(stepStart) // Tambah durasi query
	}

	// Bangun hasil response
	result := map[string]interface{}{
		"time_city_ms":      cityElapsedTotal.Milliseconds(),      // Durasi query revenue kota (query 2)
		"time_product_ms":   productElapsedTotal.Milliseconds(),   // Durasi query produk (query 3)
		"time_retention_ms": retentionElapsedTotal.Milliseconds(), // Durasi query retention (query 4)
		"time_top_ms":       topElapsedTotal.Milliseconds(),       // Durasi query top customer (query 1)
		"time_total_ms":     time.Since(startTime).Milliseconds(), // Total durasi handler
		"db_rounds":         dbRounds,                             // Jumlah loop query DB
		"io_bytes":          ioStats.BytesRead,                    // Total byte file I/O
		"io_elapsed_ms":     ioElapsed.Milliseconds(),             // Durasi file I/O
		"io_file":           ioFileKey,                            // Key file I/O
		"io_loops":          ioStats.Loops,                        // Jumlah loop file I/O
		"io_rounds":         minRounds,                            // Jumlah loop file I/O
		"params": map[string]interface{}{
			"limit":      maxResults,     // Limit hasil query
			"min_orders": minOrderCount,  // Minimum order
			"category":   categoryFilter, // Filter kategori
		},
		"top_customers":       topCustomers,       // Hasil query top customer (query 1)
		"revenue_by_city":     revenueByCity,      // Hasil query revenue kota (query 2)
		"product_performance": productPerformance, // Hasil query produk (query 3)
		"user_retention":      retention,          // Hasil query retention (query 4)
	}

	w.Header().Set("Content-Type", "application/json") // Set header response
	data, _ := json.MarshalIndent(result, "", "  ")    // Encode ke JSON
	w.Write(data)                                      // Kirim response ke client
}

// ioDelayResult struct untuk hasil simulasi file I/O
type ioDelayResult struct {
	BytesRead int64         // Total byte dibaca
	Loops     int           // Jumlah loop
	Elapsed   time.Duration // Durasi simulasi
}

// ioFileMap adalah map key ke path file untuk simulasi I/O
var ioFileMap = map[string]string{
	"array1":       filepath.Join("data", "json", "array1.json"),
	"array2":       filepath.Join("data", "json", "array2.json"),
	"json_payload": filepath.Join("data", "json", "json_payload.json"),
	"large_users":  filepath.Join("data", "csv", "large_users.csv"),
	"banyak_user":  filepath.Join("data", "csv", "Banyak_User.csv"),
}

// resolveIOFile mengembalikan path file dari key
func resolveIOFile(fileKey string) (string, bool) {
	path, ok := ioFileMap[fileKey] // Ambil path dari map
	return path, ok                // Return path dan status
}

// runIODelay melakukan simulasi file I/O dengan membaca file berulang kali
func runIODelay(fileKey string, minRounds int) (ioDelayResult, error) {
	result := ioDelayResult{} // Inisialisasi hasil
	if minRounds <= 0 {
		return result, nil // Jika loop <= 0, return kosong
	}

	path, ok := resolveIOFile(fileKey) // Ambil path file
	if !ok {
		return result, fmt.Errorf("unsupported io_file: %s", fileKey) // Error jika key tidak ditemukan
	}

	start := time.Now()             // Catat waktu mulai
	buffer := make([]byte, 32*1024) // Buffer untuk baca file
	for result.Loops < minRounds {
		file, err := os.Open(path) // Buka file
		if err != nil {
			return result, err // Error jika gagal buka
		}

		n, copyErr := io.CopyBuffer(io.Discard, file, buffer) // Baca file ke buffer
		result.BytesRead += n                                 // Tambah byte yang dibaca
		result.Loops++                                        // Tambah loop
		closeErr := file.Close()                              // Tutup file

		if copyErr != nil {
			return result, copyErr // Error jika gagal copy
		}
		if closeErr != nil {
			return result, closeErr // Error jika gagal tutup
		}
	}

	result.Elapsed = time.Since(start) // Catat durasi
	return result, nil                 // Return hasil
}
