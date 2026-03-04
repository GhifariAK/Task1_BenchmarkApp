package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
)

func main() {
	// UBAH DEFAULT: Jadi 100.000 sesuai request
	outPath := flag.String("out", "data/json/json_payload2.json", "output file path")
	array1Count := flag.Int("array1", 10_000, "number of items in array1")
	array2Count := flag.Int("array2", 10_000, "number of items in array2")
	targetMB := flag.Int64("target_mb", 0, "approximate total file size in MB")
	flag.Parse()

	file, err := os.Create(*outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create file: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	writer := bufio.NewWriterSize(file, 1024*1024)
	defer writer.Flush() // Flush manual di akhir loop

	// Helper untuk write string
	write := func(s string) {
		_, _ = writer.WriteString(s)
	}

	write("{\n  \"array1\": [")

	// --- GENERATE ARRAY 1 ---
	// Mulai dari ID 1 sampai 100.000
	id := 1
	if *targetMB > 0 {
		// Logika MB (kalau pakai flag target_mb)
		targetBytes := *targetMB * 1024 * 1024
		halfBytes := targetBytes / 2
		// Array 1
		lastId, written := writeArrayByTarget(write, id, halfBytes, 0)

		write("],\n  \"array2\": [")

		// Array 2: Mundur sedikit biar ada yang match
		// Kita ambil start ID dari separuh ID terakhir array 1
		startId2 := lastId / 2
		if startId2 < 1 {
			startId2 = 1
		}

		_, _ = writeArrayByTarget(write, startId2, targetBytes, written)
	} else {
		// --- LOGIKA UTAMA (COUNT BASED) ---

		// 1. Tulis Array 1 (misal 100rb)
		// ID: 1 s/d 100.000
		writeArrayByCount(write, 1, *array1Count)

		write("],\n  \"array2\": [")

		// 2. Tulis Array 2 (misal 100rb)
		// SUPAYA ADA YANG SAMA (MATCH):
		// Kita set Start ID Array 2 mundur ke tengah-tengah Array 1.
		// Misal Array 1 = 100.000, maka Array 2 mulai dari 50.000.
		// Jadi ID 50.000 s/d 100.000 akan MATCH (sama).
		overlapStart := *array1Count / 2
		if overlapStart < 1 {
			overlapStart = 1
		}

		// ID: 50.000 s/d 150.000
		writeArrayByCount(write, overlapStart, *array2Count)
	}

	write("]\n}\n")

	writer.Flush()
	fmt.Printf("Berhasil generate JSON ke %s\n", *outPath)
	fmt.Printf("- Array 1: %d item\n", *array1Count)
	fmt.Printf("- Array 2: %d item\n", *array2Count)
	fmt.Println("- Estimasi Match ID: ~50% overlapping")
}

func writeArrayByCount(write func(string), startID int, count int) int {
	first := true
	id := startID
	for i := 0; i < count; i++ {
		if !first {
			write(",")
		}
		first = false
		write(itemJSON(id))
		id++
	}
	return id
}

func writeArrayByTarget(write func(string), startID int, targetBytes int64, bytesWritten int64) (int, int64) {
	first := true
	id := startID
	// Estimasi kasar, karena kita nulis per item
	for bytesWritten < targetBytes {
		if !first {
			write(",")
		}
		first = false
		payload := itemJSON(id)
		write(payload)
		bytesWritten += int64(len(payload))
		id++
	}
	return id, bytesWritten
}

func itemJSON(id int) string {
	age := 18 + (id % 60)
	// Kita buat string manual biar cepat
	return fmt.Sprintf(`{"id":%d,"name":"User-%d","age":%d}`, id, id, age)
}
