package main // Main package aplikasi

import (
	"container/heap"  // Untuk struktur heap
	"crypto/sha256"   // Untuk hashing SHA256
	"encoding/binary" // Untuk konversi byte ke angka
	"encoding/csv"    // Untuk parsing file CSV
	"encoding/json"   // Untuk encode/decode JSON
	"io"              // Untuk operasi I/O
	"log"             // Untuk logging
	"net/http"        // Untuk HTTP handler
	"os"              // Untuk operasi file
	"sort"            // Untuk sorting slice
	"strconv"         // Untuk konversi string ke int
	"time"            // Untuk pengukuran waktu
)

// prosess yang dilakuin di handller ini
// Baca CSV secara streaming supaya hemat memori.
// Filter data berdasarkan city dan status (kalau diberikan).
// Hitung statistik dasar (min/max/avg age, hitung per city/status).
// Ambil top N umur tertinggi, lalu urutkan sebelum response.
// Tambah beban CPU per baris (work iterasi hash).

// contoh data didalem csv :
// name,age,email,city,status
// David Moore,23,user_1@outlook.com,Manado,inactive
// Isabella Martin,33,user_2@zoho.com,Balikpapan,pending
// Sarah Williams,23,user_3@gmail.com,Jakarta,active
// John Smith,28,user_4@zoho.com,Balikpapan,active

// ProcessCSVCPUBound membaca file CSV dan melakukan proses berat pada setiap baris, lalu mengembalikan hasil agregasi.
func ProcessCSVCPUBound(w http.ResponseWriter, r *http.Request) {
	start := time.Now() // Mulai timer total proses handler

	// Query params
	cityFilter := r.URL.Query().Get("city")     // Ambil filter kota dari query
	statusFilter := r.URL.Query().Get("status") // Ambil filter status dari query
	cpuWorkIterations := 200                    // Default iterasi CPU
	if v := r.URL.Query().Get("work"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cpuWorkIterations = n // Override iterasi CPU jika ada query work
		}
	}
	topCount := 50 // Default jumlah top N
	if v := r.URL.Query().Get("top"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			topCount = n // Override jumlah top N jika ada query top
		}
	}

	// --- 1. Buka file CSV dan ukur waktu buka file ---
	openFileStart := time.Now()                           // Mulai timer buka file
	file, err := os.Open("/app/data/csv/large_users.csv") // Buka file CSV utama
	openFileElapsed := time.Since(openFileStart)          // Durasi buka file
	if err != nil {
		http.Error(w, err.Error(), 500) // Kirim error jika gagal buka file
		return
	}
	defer file.Close() // Tutup file setelah selesai

	// --- 2. Ukur waktu parsing/iterasi CSV saja (tanpa statistik/cpu/topN) ---
	parseOnlyStart := time.Now()                                 // Mulai timer parsing CSV
	parseOnlyReader := csv.NewReader(&struct{ io.Reader }{file}) // Reader CSV untuk parsing saja
	file.Seek(0, 0)                                              // Reset posisi file ke awal
	_, _ = parseOnlyReader.Read()                                // Lewati header CSV
	for {
		_, err := parseOnlyReader.Read() // Baca baris CSV
		if err == io.EOF {
			break // Selesai parsing
		}
		if err != nil {
			break // Error parsing
		}
	}
	timeParseCSV := time.Since(parseOnlyStart) // Durasi parsing CSV

	// --- 3. Proses CSV: filter, statistik, cpu, topN ---
	file.Seek(0, 0)               // Reset posisi file ke awal
	reader := csv.NewReader(file) // Reader CSV untuk proses utama
	_, _ = reader.Read()          // Lewati header CSV

	rowsScanned, rowsMatched := 0, 0                   // Counter baris dibaca dan lolos filter
	ageTotal, ageMin, ageMax := 0, int(^uint(0)>>1), 0 // Total, min, max umur
	cityCounts := make(map[string]int)                 // Map kota ke jumlah user
	statusCounts := make(map[string]int)               // Map status ke jumlah user
	cpuDigest := uint64(0)                             // Digest hash CPU
	topHeap := &csvTopHeap{}                           // Heap untuk top N umur
	heap.Init(topHeap)                                 // Inisialisasi heap
	timeStatMs := int64(0)                             // Total waktu statistik
	timeCpuUs := int64(0)                              // Total waktu CPU
	// timeTopNHeapNs mengukur waktu proses heap (push/replace/fix) untuk top N selama loop utama, dalam nanodetik
	timeTopNHeapNs := int64(0) // Total waktu heap (nanodetik)

	loopMainStart := time.Now() // Mulai timer loop utama
	for {
		record, err := reader.Read() // Baca baris CSV
		if err == io.EOF {
			break // Selesai
		}
		if err != nil || len(record) < 5 {
			continue // Lewati error/kurang kolom
		}
		rowsScanned++                       // Tambah counter baris dibaca
		name := record[0]                   // Nama user
		age, err := strconv.Atoi(record[1]) // Umur user
		if err != nil {
			continue // Lewati error umur
		}
		email, city, status := record[2], record[3], record[4] // Email, kota, status
		if cityFilter != "" && city != cityFilter {
			continue // Lewati jika tidak cocok filter kota
		}
		if statusFilter != "" && status != statusFilter {
			continue // Lewati jika tidak cocok filter status
		}
		statStart := time.Now() // Mulai timer statistik
		rowsMatched++           // Tambah counter baris lolos filter
		ageTotal += age         // Tambah total umur
		cityCounts[city]++      // Tambah jumlah user untuk kota ini
		statusCounts[status]++  // Tambah jumlah user untuk status ini
		if age < ageMin {
			ageMin = age // Update umur minimum
		}
		if age > ageMax {
			ageMax = age // Update umur maksimum
		}
		timeStatMs += time.Since(statStart).Milliseconds() // Akumulasi waktu statistik

		cpuStart := time.Now()                                                              // Mulai timer CPU
		payload := name + "|" + email + "|" + city + "|" + status + "|" + strconv.Itoa(age) // Gabungkan data
		for i := 0; i < cpuWorkIterations; i++ {
			sum := sha256.Sum256([]byte(payload))            // Hash payload
			cpuDigest ^= binary.LittleEndian.Uint64(sum[:8]) // XOR hash ke digest
			payload = strconv.FormatUint(cpuDigest, 16)      // Update payload
		}
		timeCpuUs += time.Since(cpuStart).Microseconds() // Akumulasi waktu CPU

		item := csvTopItem{ // Buat item untuk heap
			Age: age,
			Row: CSVUser{
				ID:     rowsMatched,
				Name:   name,
				Age:    age,
				Email:  email,
				City:   city,
				Status: status,
			},
		}
		heapStart := time.Now() // Mulai timer heap
		if topHeap.Len() < topCount {
			heap.Push(topHeap, item) // Push ke heap
		} else if (*topHeap)[0].Age < age {
			(*topHeap)[0] = item // Replace jika lebih besar
			heap.Fix(topHeap, 0) // Perbaiki heap
		}
		timeTopNHeapNs += time.Since(heapStart).Nanoseconds() // Akumulasi waktu heap
	}
	timeLoopMainMs := float64(time.Since(loopMainStart).Nanoseconds()) / 1e6 // Durasi loop utama (ms)

	// --- 4. Ambil dan urutkan top N umur tertinggi ---
	topSortStart := time.Now()                      // Mulai timer sortir top N
	topResults := make([]CSVUser, 0, topHeap.Len()) // Slice hasil top N
	for topHeap.Len() > 0 {
		item := heap.Pop(topHeap).(csvTopItem)    // Pop item dari heap
		topResults = append(topResults, item.Row) // Tambahkan ke slice hasil
	}
	sort.Slice(topResults, func(i, j int) bool { return topResults[i].Age > topResults[j].Age }) // Urutkan dari umur terbesar ke terkecil
	timeTopSortMs := time.Since(topSortStart).Milliseconds()                                     // Durasi sortir top N (ms)

	// --- 5. Serialisasi JSON ---
	jsonStart := time.Now() // Mulai timer serialisasi JSON
	avgAge := 0             // Rata-rata umur
	if rowsMatched > 0 {
		avgAge = ageTotal / rowsMatched // Hitung rata-rata umur jika ada data
	} else {
		ageMin, ageMax = 0, 0 // Jika tidak ada data, set min/max ke 0
	}
	response := map[string]interface{}{ // Map hasil response JSON
		"scanned_records":           rowsScanned,                    // Jumlah baris dibaca
		"filtered_records":          rowsMatched,                    // Jumlah baris lolos filter
		"avg_age":                   avgAge,                         // Rata-rata umur
		"min_age":                   ageMin,                         // Umur minimum
		"max_age":                   ageMax,                         // Umur maksimum
		"cities":                    cityCounts,                     // Statistik kota
		"statuses":                  statusCounts,                   // Statistik status
		"cpu_digest":                cpuDigest,                      // Digest CPU
		"top":                       topResults,                     // Data top N umur
		"time_openfile_ms":          openFileElapsed.Milliseconds(), // Waktu buka file
		"time_parse_csv_ms":         timeParseCSV.Milliseconds(),    // Waktu parsing CSV
		"time_stat_ms":              float64(timeStatMs),            // Waktu statistik
		"time_cpu_per_row_total_ms": float64(timeCpuUs) / 1e3,       // Waktu CPU per baris
		// time_topN_heap_ms: waktu total (ms) untuk operasi heap (push/replace/fix) top N selama proses loop utama
		// time_loop_main_ms: waktu total (ms) untuk seluruh proses loop utama (proses 3: filter, statistik, cpu, heap)
		"time_loop_main_ms": timeLoopMainMs,                // Waktu total loop utama
		"time_topN_heap_ms": float64(timeTopNHeapNs) / 1e6, // Waktu heap top N
		"time_topN_sort_ms": timeTopSortMs,                 // Waktu sortir top N
	}
	timeJsonMs := time.Since(jsonStart).Milliseconds() // Durasi serialisasi JSON
	totalElapsed := time.Since(start).Milliseconds()   // Durasi total handler
	response["time_json_serialize_ms"] = timeJsonMs    // Tambah waktu serialisasi JSON ke response
	response["time_total_ms"] = totalElapsed           // Tambah waktu total ke response

	w.Header().Set("Content-Type", "application/json")    // Set header response JSON
	w.WriteHeader(http.StatusOK)                          // Set status OK
	respData, _ := json.MarshalIndent(response, "", "  ") // Marshal response ke JSON
	w.Write(respData)                                     // Kirim response ke client
}

// openCSVFile membuka file CSV dan mengukur waktu buka file.
// Mengembalikan durasi waktu buka, pointer file, dan error jika ada.
func openCSVFile(path string) (time.Duration, *os.File, error) {
	start := time.Now()
	file, err := os.Open(path)
	elapsed := time.Since(start)
	return elapsed, file, err
}

// processCSVRows membaca seluruh baris CSV, melakukan filter, hitung statistik dasar,
// menambah beban CPU per baris, dan mengumpulkan top N umur tertinggi ke dalam heap.
// Mengembalikan waktu statistik, waktu CPU total, statistik hasil, dan heap top N.
func processCSVRows(
	reader *csv.Reader,
	cityFilter, statusFilter string,
	cpuWorkIterations, topCount int,
) (
	statElapsed time.Duration,
	cpuTimeTotal int64,
	rowsScanned, rowsMatched, ageTotal, ageMin, ageMax int,
	cityCounts, statusCounts map[string]int,
	cpuDigest uint64,
	minHeap *csvTopHeap,
) {
	ageMin = int(^uint(0) >> 1)         // Inisialisasi umur minimum
	ageMax = 0                          // Inisialisasi umur maksimum
	cityCounts = make(map[string]int)   // Map kota ke jumlah
	statusCounts = make(map[string]int) // Map status ke jumlah
	minHeap = &csvTopHeap{}             // Heap untuk top N
	heap.Init(minHeap)                  // Inisialisasi heap
	for {
		record, err := reader.Read() // Baca baris CSV
		if err == io.EOF {
			break // Selesai jika EOF
		}
		if err != nil {
			log.Printf("csv read error: %v", err) // Log error baca CSV
			continue                              // Lewati baris error
		}
		if len(record) < 5 {
			log.Printf("csv row has %d columns, expected 5: %v", len(record), record) // Log error kolom
			continue                                                                  // Lewati baris kurang kolom
		}
		rowsScanned++                       // Tambah jumlah baris dibaca
		name := record[0]                   // Nama user
		age, err := strconv.Atoi(record[1]) // Umur user
		if err != nil {
			log.Printf("invalid age value: %q", record[1]) // Log error umur
			continue                                       // Lewati baris error umur
		}
		email := record[2]  // Email user
		city := record[3]   // Kota user
		status := record[4] // Status user
		// Filter berdasarkan city dan status jika diberikan
		if cityFilter != "" && city != cityFilter {
			continue // Lewati jika tidak cocok filter kota
		}
		if statusFilter != "" && status != statusFilter {
			continue // Lewati jika tidak cocok filter status
		}
		// Hitung statistik dasar (min/max/avg, count per city/status)
		statStart := time.Now()
		rowsMatched++          // Tambah jumlah baris lolos filter
		ageTotal += age        // Tambah total umur
		cityCounts[city]++     // Tambah jumlah kota
		statusCounts[status]++ // Tambah jumlah status
		if age < ageMin {
			ageMin = age // Update umur minimum
		}
		if age > ageMax {
			ageMax = age // Update umur maksimum
		}
		statElapsed += time.Since(statStart)
		// Tambah beban CPU per baris (work iterasi hash)
		cpuStart := time.Now()
		payload := name + "|" + email + "|" + city + "|" + status + "|" + strconv.Itoa(age) // Gabungkan data
		for i := 0; i < cpuWorkIterations; i++ {
			sum := sha256.Sum256([]byte(payload))            // Hash payload
			cpuDigest ^= binary.LittleEndian.Uint64(sum[:8]) // XOR hash ke digest
			payload = strconv.FormatUint(cpuDigest, 16)      // Update payload
		}
		cpuTimeTotal += time.Since(cpuStart).Microseconds()
		// Masukkan ke heap untuk top N umur tertinggi
		item := csvTopItem{
			Age: age,
			Row: CSVUser{
				ID:     rowsMatched,
				Name:   name,
				Age:    age,
				Email:  email,
				City:   city,
				Status: status,
			},
		}
		if minHeap.Len() < topCount {
			heap.Push(minHeap, item) // Push ke heap
		} else if (*minHeap)[0].Age < age {
			(*minHeap)[0] = item // Replace jika lebih besar
			heap.Fix(minHeap, 0) // Perbaiki heap
		}
	}
	return
}

// getTopNSorted mengambil seluruh data dari heap top N,
// lalu mengurutkan slice hasilnya dari umur terbesar ke terkecil.
// Mengembalikan durasi waktu sortir dan slice hasil top N.
func getTopNSorted(minHeap *csvTopHeap) (time.Duration, []CSVUser) {
	start := time.Now()
	var topResults []CSVUser
	for minHeap.Len() > 0 {
		item := heap.Pop(minHeap).(csvTopItem)    // Pop item dari heap
		topResults = append(topResults, item.Row) // Tambahkan ke slice
	}
	// Urutkan dari umur terbesar ke terkecil
	sort.Slice(topResults, func(i, j int) bool {
		return topResults[i].Age > topResults[j].Age
	})
	elapsed := time.Since(start)
	return elapsed, topResults
}

// csvTopItem struct untuk item heap
type csvTopItem struct {
	Age int     // Umur untuk urutan
	Row CSVUser // Data user
}

// csvTopHeap adalah slice item heap
type csvTopHeap []csvTopItem

// Implementasi interface heap untuk csvTopHeap
func (h csvTopHeap) Len() int           { return len(h) }              // Panjang heap
func (h csvTopHeap) Less(i, j int) bool { return h[i].Age < h[j].Age } // Urutkan berdasarkan umur
func (h csvTopHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }    // Tukar elemen
func (h *csvTopHeap) Push(x interface{}) {
	*h = append(*h, x.(csvTopItem)) // Tambah item ke heap
}
func (h *csvTopHeap) Pop() interface{} {
	old := *h        // Ambil slice lama
	n := len(old)    // Panjang slice
	item := old[n-1] // Ambil item terakhir
	*h = old[:n-1]   // Potong slice
	return item      // Return item
}
