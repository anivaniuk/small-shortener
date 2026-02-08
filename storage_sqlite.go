package main

import (
	"database/sql"

	_ "github.com/mattn/go-sqlite3"
)

// SQLiteStorage implements Storage interface using SQLite
type SQLiteStorage struct {
	db          *sql.DB
	stmtInsert  *sql.Stmt
	stmtGetByID *sql.Stmt
}

// NewSQLiteStorage creates a new SQLite storage backend
func NewSQLiteStorage(dbPath string) (*SQLiteStorage, error) {
	if dbPath == "" {
		dbPath = "urls.db"
	}

	// Enable WAL mode and set busy timeout via connection string
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL")
	if err != nil {
		return nil, err
	}

	// SQLite works best with a single writer connection
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	// Create table
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			original_url TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		db.Close()
		return nil, err
	}

	s := &SQLiteStorage{db: db}

	// Prepare statements for better performance
	s.stmtInsert, err = db.Prepare("INSERT INTO urls (original_url) VALUES (?)")
	if err != nil {
		db.Close()
		return nil, err
	}

	s.stmtGetByID, err = db.Prepare("SELECT original_url FROM urls WHERE id = ?")
	if err != nil {
		s.stmtInsert.Close()
		db.Close()
		return nil, err
	}

	return s, nil
}

func (s *SQLiteStorage) Close() error {
	if s.stmtInsert != nil {
		s.stmtInsert.Close()
	}
	if s.stmtGetByID != nil {
		s.stmtGetByID.Close()
	}
	return s.db.Close()
}

func (s *SQLiteStorage) GetByCode(code string) (string, error) {
	id, err := DecodeID(code)
	if err != nil {
		return "", ErrURLNotFound
	}
	var originalURL string
	err = s.stmtGetByID.QueryRow(id).Scan(&originalURL)
	if err == sql.ErrNoRows {
		return "", ErrURLNotFound
	}
	if err != nil {
		return "", err
	}
	return originalURL, nil
}

func (s *SQLiteStorage) CreateShortURL(originalURL string) (string, error) {
	result, err := s.stmtInsert.Exec(originalURL)
	if err != nil {
		return "", err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return "", err
	}
	return EncodeID(id), nil
}
