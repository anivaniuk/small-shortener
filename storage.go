package main

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrURLNotFound = errors.New("short URL not found")
	ErrInvalidCode = errors.New("invalid code format")
	ErrInvalidURL  = errors.New("invalid URL format")
	ErrURLRequired = errors.New("URL is required")
)

// Storage defines the interface for URL storage backends
type Storage interface {
	Close() error
	GetByCode(code string) (string, error)
	CreateShortURL(originalURL string) (string, error)
}

// StorageConfig holds configuration for storage backends
type StorageConfig struct {
	Type string // "sqlite" or "postgres"

	// SQLite options
	SQLitePath string

	// PostgreSQL options
	PostgresHost     string
	PostgresPort     string
	PostgresUser     string
	PostgresPassword string
	PostgresDBName   string
	PostgresSSLMode  string
}

// NewStorage creates a new storage backend based on configuration
func NewStorage(cfg StorageConfig) (Storage, error) {
	switch cfg.Type {
	case "sqlite", "":
		return NewSQLiteStorage(cfg.SQLitePath)
	case "postgres":
		return NewPostgresStorage(cfg)
	default:
		return nil, fmt.Errorf("unknown storage type: %s", cfg.Type)
	}
}

// EncodeID encodes an int64 ID to a Base64URL string (no padding)
func EncodeID(id int64) string {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(id))
	// Trim leading zeros for shorter codes
	for len(buf) > 1 && buf[0] == 0 {
		buf = buf[1:]
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// DecodeID decodes a Base64URL string back to an int64 ID
func DecodeID(code string) (int64, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil {
		return 0, ErrInvalidCode
	}
	if len(decoded) > 8 {
		return 0, ErrInvalidCode
	}
	// Pad with leading zeros to 8 bytes
	buf := make([]byte, 8)
	copy(buf[8-len(decoded):], decoded)
	return int64(binary.BigEndian.Uint64(buf)), nil
}
