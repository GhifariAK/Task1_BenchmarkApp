package main // Main package aplikasi

import (
	"encoding/json" // Untuk encode/decode JSON
	"fmt"           // Untuk format string
	"net/http"      // Untuk HTTP handler
	"sort"          // Untuk sorting slice
	"strconv"       // Untuk konversi string ke int
	"time"          // Untuk pengukuran waktu
)

// prosess yang dilakuin di handller ini
//Decode payload JSON (array1, array2).
//Compare ID untuk cari yang match.
//Merge data by ID.
//catat statistik per bucket.
//Kerja CPU tambahan berdasarkan cpu_rounds dan cpu_inner.

// ProcessJSONHeavy melakukan proses berat pada data JSON: membandingkan, menggabungkan, dan agregasi window.
func ProcessJSONHeavy(w http.ResponseWriter, r *http.Request) {
	start := time.Now() // Catat waktu mulai handler

	// Window size: ukuran bucket ID
	windowSize := 1000 // Nilai default window
	if valueText := r.URL.Query().Get("window"); valueText != "" {
		// Cek query param window
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			windowSize = value // Override jika ada query param
		}
	}

	var payload JSONPayload // Deklarasi struct untuk payload JSON
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		// Decode JSON dari request body ke struct
		http.Error(w, "invalid JSON", 400) // Kirim error jika JSON tidak valid (Contohnya gaada kurung kurawal, atau field tidak sesuai)
		return                             // Stop handler
	}

	cpuRounds := 25 // default jumlah putaran simulasi CPU
	if valueText := r.URL.Query().Get("cpu_rounds"); valueText != "" {
		// Cek query param cpu_rounds
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			cpuRounds = value // Override jika ada query param
		}
	}
	cpuInner := 6 // default inner loop simulasi CPU
	if valueText := r.URL.Query().Get("cpu_inner"); valueText != "" {
		// Cek query param cpu_inner
		if value, err := strconv.Atoi(valueText); err == nil && value > 0 {
			cpuInner = value // Override jika ada query param
		}
	}

	leftItems := payload.Array1  // Ambil array1 dari payload
	rightItems := payload.Array2 // Ambil array2 dari payload

	// Fase 1: bandingkan ID antara array
	compareStart := time.Now()          // Catat waktu mulai compare
	rightIDSet := make(map[string]bool) // Buat map untuk simpan Set ID dari array2
	for _, item := range rightItems {
		// Loop setiap item di array2
		if id, ok := item["id"]; ok {
			// Jika ada field "id"
			rightIDSet[toString(id)] = true // Simpan ID dari array2 ke map
		}
	}

	matchedIDs := make([]string, 0) // Buat Slice untuk ID yang cocok
	for _, item := range leftItems {
		// Loop setiap item di array1
		if id, ok := item["id"]; ok {
			// Jika ada field "id"
			if rightIDSet[toString(id)] {
				// Jika ID juga ada di array2
				matchedIDs = append(matchedIDs, toString(id)) // Tambahkan ke slice
			}
		}
	}
	compareElapsed := time.Since(compareStart) // Catat durasi compare

	// Fase 2: merge array berdasarkan ID
	mergeStart := time.Now()                              // Catat waktu mulai merge
	mergedByID := make(map[string]map[string]interface{}) // Buat Map ID ke item
	for _, item := range leftItems {
		// Loop array1, masukkan ke map
		if id, ok := item["id"]; ok {
			mergedByID[toString(id)] = item // Prioritaskan array1
		}
	}
	for _, item := range rightItems {
		// Loop array2, tambahkan jika ID belum ada
		if id, ok := item["id"]; ok {
			idStr := toString(id)
			if _, exists := mergedByID[idStr]; !exists {
				mergedByID[idStr] = item // Tambahkan dari array2 jika belum ada
			}
		}
	}

	// Ubah map ke slice untuk agregasi (fase selanjutnya)
	mergedItems := make([]map[string]interface{}, 0, len(mergedByID))
	for _, item := range mergedByID {
		mergedItems = append(mergedItems, item) // Tambahkan ke slice
	}
	mergeElapsed := time.Since(mergeStart) // Catat durasi merge

	// Fase 3: agregasi window
	windowStart := time.Now()               // Catat waktu mulai window
	bucketStats := make(map[int]*windowAgg) // Map bucket ke statistik
	for _, item := range mergedItems {
		// Loop setiap item hasil merge
		id := parseIntValue(item["id"]) // Ambil ID
		bucket := 0                     // Default bucket
		if id > 0 {
			bucket = (id - 1) / windowSize // Tentukan bucket
		}
		stat := bucketStats[bucket] // Ambil statistik bucket
		if stat == nil {
			stat = &windowAgg{MinAge: 999} // Inisialisasi jika belum ada stat itu yang (MinAge, maxage, totalage, count)
			bucketStats[bucket] = stat
		}
		stat.Count++                      // Tambah jumlah item (Count)
		age := parseIntValue(item["age"]) // Ambil umur
		stat.TotalAge += age              // Tambah total umur
		if age < stat.MinAge {
			stat.MinAge = age // Update umur minimum
		}
		if age > stat.MaxAge {
			stat.MaxAge = age // Update umur maksimum
		}
	}

	windowList := make([]map[string]interface{}, 0, len(bucketStats)) // Slice hasil window
	for bucket, stat := range bucketStats {
		// Loop setiap pasangan key dan value di map bucketStats
		avg := 0 // Default rata-rata
		if stat.Count > 0 {
			avg = stat.TotalAge / stat.Count // Hitung rata-rata umur
		}
		startID := bucket*windowSize + 1                        // ID awal bucket
		endID := (bucket + 1) * windowSize                      // ID akhir bucket
		windowList = append(windowList, map[string]interface{}{ // Tambahkan ke slice hasil window
			"bucket":   bucket,
			"start_id": startID,
			"end_id":   endID,
			"count":    stat.Count,
			"min_age":  stat.MinAge,
			"max_age":  stat.MaxAge,
			"avg_age":  avg,
		})
	}
	sort.Slice(windowList, func(i, j int) bool {
		// Urutkan slice window berdasarkan bucket (kecil ke besar)
		return windowList[i]["bucket"].(int) < windowList[j]["bucket"].(int)
	})
	windowElapsed := time.Since(windowStart) // Catat durasi window

	// Fase 4: simulasi kerja CPU tambahan
	cpuStart := time.Now()                                                         // Catat waktu mulai CPU
	cpuChecksum := runCPUHeavyRounds(mergedItems, matchedIDs, cpuRounds, cpuInner) // Simulasi CPU
	cpuElapsed := time.Since(cpuStart)                                             // Catat durasi CPU

	// Bangun hasil response
	result := map[string]interface{}{
		"operation":       "heavy",                          // Nama operasi
		"array1_count":    len(leftItems),                   // Jumlah item array1
		"array2_count":    len(rightItems),                  // Jumlah item array2
		"matched_count":   len(matchedIDs),                  // Jumlah ID yang match
		"merged_count":    len(mergedItems),                 // Jumlah item hasil merge
		"window_size":     windowSize,                       // Ukuran window
		"windows":         windowList,                       // List hasil window
		"cpu_rounds":      cpuRounds,                        // Putaran CPU
		"cpu_inner":       cpuInner,                         // Inner loop CPU
		"cpu_checksum":    cpuChecksum,                      // Checksum CPU
		"time_cpu_ms":     cpuElapsed.Milliseconds(),        // Durasi CPU
		"time_compare_ms": compareElapsed.Milliseconds(),    // Durasi compare
		"time_merge_ms":   mergeElapsed.Milliseconds(),      // Durasi merge
		"time_window_ms":  windowElapsed.Milliseconds(),     // Durasi window
		"time_total_ms":   time.Since(start).Milliseconds(), // Total durasi handler
	}

	w.Header().Set("Content-Type", "application/json") // Set header response
	data, _ := json.MarshalIndent(result, "", "  ")    // Encode ke JSON
	w.Write(data)                                      // Kirim response ke client
}

// toString mengubah interface{} ke string agar bisa digunakan sebagai key atau value (Helperfunction)
func toString(v interface{}) string {
	switch val := v.(type) {
	case float64:
		return fmt.Sprintf("%.0f", val) // Float jadi string tanpa desimal
	case string:
		return val // String langsung
	case int:
		return fmt.Sprintf("%d", val) // Int jadi string
	default:
		b, _ := json.Marshal(v) // Marshal ke JSON string
		return string(b)
	}
}

// windowAgg struct untuk menyimpan agregasi per bucket
type windowAgg struct {
	Count    int // Jumlah item dalam bucket
	TotalAge int // Total umur dalam bucket
	MinAge   int // Umur minimum dalam bucket
	MaxAge   int // Umur maksimum dalam bucket
}

// parseIntValue mengubah interface{} ke int, mendukung int, float64, dan string angka
func parseIntValue(v interface{}) int {
	switch val := v.(type) {
	case int:
		return val // Jika sudah int
	case float64:
		return int(val) // Jika float, konversi ke int
	case string:
		if n, err := strconv.Atoi(val); err == nil {
			return n // Jika string angka, konversi ke int
		}
	}
	return 0 // Default jika gagal
}

// runCPUHeavyRounds simulasi kerja CPU berat untuk memperlama proses handler
func runCPUHeavyRounds(items []map[string]interface{}, matchedIDs []string, rounds int, inner int) uint64 {
	if rounds <= 0 {
		return 0 // Jika rounds <= 0, return 0
	}
	if inner <= 0 {
		inner = 1 // Jika inner <= 0, set ke 1 (minimal terjadi 1 loop)
	}

	work := make([]int, 0, len(items)) // Slice kerja
	for _, item := range items {
		id := parseIntValue(item["id"])   // Ambil ID
		age := parseIntValue(item["age"]) // Ambil umur
		work = append(work, id*31+age*17) // Kombinasi id dan age untuk simulasi
	}

	// Deklarasi checksum
	var checksum uint64 = 0

	// Loop 'round' dan 'repeat' berfungsi sebagai pengali durasi.
	// Semakin besar angkanya, semakin lama CPU dipaksa bekerja di 100%.
	for round := 0; round < rounds; round++ {
		for repeat := 0; repeat < inner; repeat++ {

			// --- BAGIAN 1: SIMULASI HASHING (CPU Integer Load) ---
			// Iterasi melalui slice string (matchedIDs)
			for i, idStr := range matchedIDs {
				// Menggunakan angka 1099511628211 untuk simulasi algoritma hashing.
				// Operasi XOR (^) dan perkalian (*) membebani ALU (Arithmetic Logic Unit).
				checksum = checksum*1099511628211 ^ uint64(len(idStr)+i+round+repeat+1)
			}

			// --- BAGIAN 2: SIMULASI MATEMATIKA KOMPLEKS ---
			// Iterasi melalui slice integer (work)
			for i := range work {
				v := work[i]

				// Melakukan campuran operasi aritmatika (tambah, kali) dan bitwise (geser bit, XOR).
				// Tujuannya: Memaksa CPU melakukan perhitungan yang tidak trivial (bukan sekedar i++).
				v = (v*33 + round*7 + repeat*5 + i) ^ (v >> 3)

				// Menulis kembali ke memori (write operation)
				work[i] = v

				// Update checksum lagi. Ini memaksa compiler untuk BENAR-BENAR menjalankan
				// rumus matematika rumit di atas agar nilai checksum valid di akhir.
				checksum += uint64(v*17 + i + repeat)
			}

			// --- BAGIAN 3: SORTING ---
			// Ini memaksa CPU untuk terus membaca dan menulis ulang posisi data di RAM/Cache,
			// mencegah CPU hanya diam menunggu data (cache locality stress test).
			sort.Ints(work)
		}
	}

	return checksum // Return hasil checksum
}
