# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Context

This is a performance experiment for a "Lean System Design" article demonstrating that real-world URL shortener requirements can be met with simple single-server architecture rather than complex distributed systems.

## Build Commands

```bash
make build          # Build the url-shortener binary
make run            # Build and run with SQLite (PORT=3000, BASE_URL=http://localhost:3000)
make run-postgres   # Build and run with PostgreSQL
make clean          # Remove binaries and database files
make test           # Run all tests
make deps           # Download and tidy Go modules
```

### Auxiliary Tools

```bash
make build-loadtest   # Build load testing tool
make loadtest         # Run load test (configurable: -url, -duration, -concurrency)

make build-dbgen      # Build database generator
make dbgen            # Generate SQLite test database (DB_RECORDS=1000000000 by default)
make dbgen-postgres   # Generate PostgreSQL test database
```

## Architecture

Minimal URL shortener service supporting SQLite (WAL mode) and PostgreSQL backends.

### Core Components

- **main.go** - HTTP server setup with graceful shutdown, configurable via env vars (PORT, BASE_URL, DB_TYPE, DB_PATH, POSTGRES_*)
- **handlers.go** - HTTP handler implementing `ServeHTTP` with manual routing:
  - `GET /` - Health check (returns JSON status)
  - `POST /shorten` - Create short URL (accepts JSON `{"url": "..."}`, returns `{"shortUrl": "...", "code": "..."}`)
  - `GET /:code` - Redirect to original URL (301 Moved Permanently)
- **storage.go** - Storage interface definition and Base64URL ID encoding/decoding utilities
- **storage_sqlite.go** - SQLite implementation with WAL mode and prepared statements
- **storage_postgres.go** - PostgreSQL implementation with connection pooling

### Code Generation

Short codes are Base64URL-encoded auto-increment database IDs (no padding). The encoding:
- Converts int64 ID to big-endian bytes
- Trims leading zeros for shorter codes
- Encodes with `base64.RawURLEncoding`

Code length grows with ID: IDs 1-63 produce 1-char codes, larger IDs produce longer codes.

### Tools in cmd/

- **cmd/loadtest/** - Concurrent load tester measuring RPS and latency percentiles (p50, p90, p99)
- **cmd/dbgen/** - Bulk database generator for scale testing (optimized with batch inserts of 500 rows, transactions of 50k records, disabled journaling during SQLite generation)
