package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
)

const (
	batchSize       = 50_000    // Records per transaction
	insertBatchSize = 500       // Rows per INSERT statement
	progressFreq    = 1_000_000
)

type dbConfig struct {
	dbType   string
	db       *sql.DB
	filePath string
}

func main() {
	// Flags
	dbType := flag.String("type", "sqlite", "Database type: sqlite or postgres")
	dbPath := flag.String("db", "urls.db", "SQLite database file path")
	pgHost := flag.String("pg-host", "localhost", "PostgreSQL host")
	pgPort := flag.String("pg-port", "5432", "PostgreSQL port")
	pgUser := flag.String("pg-user", "postgres", "PostgreSQL user")
	pgPass := flag.String("pg-pass", "", "PostgreSQL password")
	pgDB := flag.String("pg-db", "urlshortener", "PostgreSQL database name")
	pgSSL := flag.String("pg-ssl", "disable", "PostgreSQL SSL mode")
	count := flag.Int64("count", 1_000_000_000, "Number of records to generate")
	flag.Parse()

	fmt.Printf("Database Generator\n")
	fmt.Printf("  Type:    %s\n", *dbType)
	if *dbType == "sqlite" {
		fmt.Printf("  Output:  %s\n", *dbPath)
	} else {
		fmt.Printf("  Host:    %s:%s\n", *pgHost, *pgPort)
		fmt.Printf("  DB:      %s\n", *pgDB)
	}
	fmt.Printf("  Records: %s\n", formatNumber(*count))
	fmt.Printf("  Batch:   %s records/tx, %d rows/insert\n", formatNumber(batchSize), insertBatchSize)
	fmt.Println()

	var cfg dbConfig
	var err error

	switch *dbType {
	case "sqlite":
		cfg, err = setupSQLite(*dbPath)
	case "postgres":
		cfg, err = setupPostgres(*pgHost, *pgPort, *pgUser, *pgPass, *pgDB, *pgSSL)
	default:
		log.Fatalf("Unknown database type: %s", *dbType)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer cfg.db.Close()

	// Handle interrupt gracefully
	interrupted := false
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println("\nInterrupted! Finishing current batch...")
		interrupted = true
	}()

	startTime := time.Now()
	var inserted int64

	fmt.Println("Generating records...")

	for inserted < *count && !interrupted {
		remaining := *count - inserted
		currentBatch := int64(batchSize)
		if remaining < currentBatch {
			currentBatch = remaining
		}

		if cfg.dbType == "sqlite" {
			err = insertBatchSQLite(cfg.db, inserted, currentBatch)
		} else {
			err = insertBatchPostgres(cfg.db, inserted, currentBatch)
		}
		if err != nil {
			log.Printf("Error at record %d: %v", inserted, err)
			break
		}

		inserted += currentBatch

		if inserted%progressFreq == 0 || inserted == *count {
			elapsed := time.Since(startTime)
			rate := float64(inserted) / elapsed.Seconds()
			eta := time.Duration(float64(*count-inserted)/rate) * time.Second
			pct := float64(inserted) / float64(*count) * 100

			fmt.Printf("\r  Progress: %s / %s (%.1f%%) | Rate: %s/s | ETA: %v    ",
				formatNumber(inserted),
				formatNumber(*count),
				pct,
				formatNumber(int64(rate)),
				eta.Round(time.Second))
		}
	}

	fmt.Println()

	// Finalize
	if cfg.dbType == "sqlite" {
		fmt.Println("Switching to WAL mode...")
		cfg.db.Exec("PRAGMA journal_mode=WAL")
		cfg.db.Exec("PRAGMA synchronous=NORMAL")
	} else if cfg.dbType == "postgres" {
		fmt.Println("Resetting sequence to match max ID...")
		cfg.db.Exec("SELECT setval('urls_id_seq', (SELECT MAX(id) FROM urls))")
	}

	elapsed := time.Since(startTime)
	fmt.Println()
	fmt.Printf("Done!\n")
	fmt.Printf("  Total records: %s\n", formatNumber(inserted))
	fmt.Printf("  Total time:    %v\n", elapsed.Round(time.Second))
	fmt.Printf("  Avg rate:      %s records/s\n", formatNumber(int64(float64(inserted)/elapsed.Seconds())))

	if cfg.dbType == "sqlite" {
		if info, err := os.Stat(cfg.filePath); err == nil {
			fmt.Printf("  File size:     %.2f GB\n", float64(info.Size())/(1024*1024*1024))
		}
	}
}

func setupSQLite(dbPath string) (dbConfig, error) {
	// Remove existing database
	os.Remove(dbPath)

	// Open database with optimizations for bulk insert
	dsn := dbPath + "?_journal_mode=OFF&_synchronous=OFF&_locking_mode=EXCLUSIVE"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return dbConfig{}, err
	}

	db.SetMaxOpenConns(1)

	// Apply PRAGMA optimizations
	pragmas := []string{
		"PRAGMA page_size=32768",
		"PRAGMA cache_size=-2000000",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA mmap_size=4294967296",
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			log.Printf("Warning: %s failed: %v", pragma, err)
		}
	}

	// Create table
	_, err = db.Exec(`
		CREATE TABLE urls (
			id INTEGER PRIMARY KEY,
			original_url TEXT NOT NULL,
			created_at TEXT DEFAULT (datetime('now'))
		)
	`)
	if err != nil {
		db.Close()
		return dbConfig{}, err
	}

	return dbConfig{dbType: "sqlite", db: db, filePath: dbPath}, nil
}

func setupPostgres(host, port, user, pass, dbname, sslmode string) (dbConfig, error) {
	connStr := fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=%s",
		host, port, user, dbname, sslmode)
	if pass != "" {
		connStr += fmt.Sprintf(" password=%s", pass)
	}

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return dbConfig{}, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	if err := db.Ping(); err != nil {
		db.Close()
		return dbConfig{}, fmt.Errorf("failed to connect: %w", err)
	}

	// Drop and recreate table for clean generation
	db.Exec("DROP TABLE IF EXISTS urls")

	// Create table matching main app schema
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id BIGSERIAL PRIMARY KEY,
			original_url TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		db.Close()
		return dbConfig{}, err
	}

	return dbConfig{dbType: "postgres", db: db}, nil
}

func insertBatchSQLite(db *sql.DB, startID, count int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Pre-build multi-value INSERT statement
	placeholders := make([]string, insertBatchSize)
	for i := range placeholders {
		placeholders[i] = "(?,?)"
	}
	multiInsertSQL := "INSERT INTO urls (id, original_url) VALUES " + strings.Join(placeholders, ",")

	stmtMulti, err := tx.Prepare(multiInsertSQL)
	if err != nil {
		return err
	}
	defer stmtMulti.Close()

	stmtSingle, err := tx.Prepare("INSERT INTO urls (id, original_url) VALUES (?,?)")
	if err != nil {
		return err
	}
	defer stmtSingle.Close()

	args := make([]interface{}, insertBatchSize*2)

	var i int64
	for i = 0; i < count; {
		remaining := count - i

		if remaining >= int64(insertBatchSize) {
			for j := 0; j < insertBatchSize; j++ {
				id := startID + i + int64(j) + 1
				url := fmt.Sprintf("https://example.com/articles/category/technology/posts/%d/comments?ref=homepage&utm_source=search&utm_medium=organic", id)
				args[j*2] = id
				args[j*2+1] = url
			}

			if _, err := stmtMulti.Exec(args...); err != nil {
				return err
			}
			i += int64(insertBatchSize)
		} else {
			id := startID + i + 1
			url := fmt.Sprintf("https://example.com/articles/category/technology/posts/%d/comments?ref=homepage&utm_source=search&utm_medium=organic", id)
			if _, err := stmtSingle.Exec(id, url); err != nil {
				return err
			}
			i++
		}
	}

	return tx.Commit()
}

func insertBatchPostgres(db *sql.DB, startID, count int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Pre-build multi-value INSERT statement with PostgreSQL placeholders ($1, $2, ...)
	// Use explicit IDs to avoid sequence overhead
	placeholders := make([]string, insertBatchSize)
	for i := 0; i < insertBatchSize; i++ {
		placeholders[i] = fmt.Sprintf("($%d,$%d)", i*2+1, i*2+2)
	}
	multiInsertSQL := "INSERT INTO urls (id, original_url) VALUES " + strings.Join(placeholders, ",")

	stmtMulti, err := tx.Prepare(multiInsertSQL)
	if err != nil {
		return err
	}
	defer stmtMulti.Close()

	stmtSingle, err := tx.Prepare("INSERT INTO urls (id, original_url) VALUES ($1, $2)")
	if err != nil {
		return err
	}
	defer stmtSingle.Close()

	args := make([]interface{}, insertBatchSize*2)

	var i int64
	for i = 0; i < count; {
		remaining := count - i

		if remaining >= int64(insertBatchSize) {
			for j := 0; j < insertBatchSize; j++ {
				id := startID + i + int64(j) + 1
				url := fmt.Sprintf("https://example.com/articles/category/technology/posts/%d/comments?ref=homepage&utm_source=search&utm_medium=organic", id)
				args[j*2] = id
				args[j*2+1] = url
			}

			if _, err := stmtMulti.Exec(args...); err != nil {
				return err
			}
			i += int64(insertBatchSize)
		} else {
			id := startID + i + 1
			url := fmt.Sprintf("https://example.com/articles/category/technology/posts/%d/comments?ref=homepage&utm_source=search&utm_medium=organic", id)
			if _, err := stmtSingle.Exec(id, url); err != nil {
				return err
			}
			i++
		}
	}

	return tx.Commit()
}

func formatNumber(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}

	s := fmt.Sprintf("%d", n)
	result := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result += ","
		}
		result += string(c)
	}
	return result
}
