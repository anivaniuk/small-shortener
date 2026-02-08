package main

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// PostgresStorage implements Storage interface using PostgreSQL
type PostgresStorage struct {
	db          *sql.DB
	stmtInsert  *sql.Stmt
	stmtGetByID *sql.Stmt
}

// NewPostgresStorage creates a new PostgreSQL storage backend
func NewPostgresStorage(cfg StorageConfig) (*PostgresStorage, error) {
	// Set defaults
	host := cfg.PostgresHost
	if host == "" {
		host = "localhost"
	}
	port := cfg.PostgresPort
	if port == "" {
		port = "5432"
	}
	user := cfg.PostgresUser
	if user == "" {
		user = "postgres"
	}
	dbname := cfg.PostgresDBName
	if dbname == "" {
		dbname = "urlshortener"
	}
	sslmode := cfg.PostgresSSLMode
	if sslmode == "" {
		sslmode = "disable"
	}

	connStr := fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=%s statement_timeout=5000 connect_timeout=5 application_name=url-shortener",
		host, port, user, dbname, sslmode)
	if cfg.PostgresPassword != "" {
		connStr += fmt.Sprintf(" password=%s", cfg.PostgresPassword)
	}

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}

	// Configure connection pool
	db.SetMaxOpenConns(100)
	db.SetMaxIdleConns(100)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to connect to postgres: %w", err)
	}

	// Create table
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id BIGSERIAL PRIMARY KEY,
			original_url TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		db.Close()
		return nil, err
	}

	s := &PostgresStorage{db: db}

	// Prepare statements for better performance
	// PostgreSQL uses $1, $2 for placeholders and RETURNING for getting inserted ID
	s.stmtInsert, err = db.Prepare("INSERT INTO urls (original_url) VALUES ($1) RETURNING id")
	if err != nil {
		db.Close()
		return nil, err
	}

	s.stmtGetByID, err = db.Prepare("SELECT original_url FROM urls WHERE id = $1")
	if err != nil {
		s.stmtInsert.Close()
		db.Close()
		return nil, err
	}

	return s, nil
}

func (s *PostgresStorage) Close() error {
	if s.stmtInsert != nil {
		s.stmtInsert.Close()
	}
	if s.stmtGetByID != nil {
		s.stmtGetByID.Close()
	}
	return s.db.Close()
}

func (s *PostgresStorage) GetByCode(code string) (string, error) {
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

func (s *PostgresStorage) CreateShortURL(originalURL string) (string, error) {
	var id int64
	err := s.stmtInsert.QueryRow(originalURL).Scan(&id)
	if err != nil {
		return "", err
	}
	return EncodeID(id), nil
}
