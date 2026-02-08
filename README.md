# Lean URL Shortener

A minimal URL shortener service demonstrating that real-world scale requirements can be achieved with a simple single-server architecture.

This project accompanies the article **"Lean System Design: URL Shortener"** which challenges the typical system design interview assumptions about scale requirements.

## Motivation

System design interviews often propose requirements like "100 million URLs per day" for URL shorteners. However, real-world analysis shows that even the largest players like Bitly handle significantly less:

| Metric | Interview Requirements | Bitly (Real-World) |
|--------|----------------------|-------------------|
| Writes/second | ~1,160 | ~93 |
| Reads/second | ~11,600 | ~3,820 |

This project proves that a single Go binary with SQLite can handle **2,500+ writes/sec** and **15,000+ reads/sec** on modest hardware - exceeding both interview and real-world requirements.

## Architecture

```
┌─────────────┐     ┌──────────────┐     ┌─────────────────────┐
│   Client    │────▶│  HTTP Server │────▶│  SQLite/PostgreSQL  │
└─────────────┘     └──────────────┘     └─────────────────────┘
```

**Design choices:**
- **No hashing** - Uses auto-increment IDs encoded to Base64URL for short codes
- **No distributed ID generator** - Simplicity over premature complexity
- **SQLite with WAL mode** - High performance for single-node deployment
- **PostgreSQL option** - For higher availability requirements

## Quick Start

```bash
# Build and run (SQLite, default)
make run

# Or with PostgreSQL
make run-postgres POSTGRES_HOST=localhost POSTGRES_PASSWORD=yourpassword
```

The server starts at `http://localhost:3000`.

## PostgreSQL Setup

### Run Server with PostgreSQL

```bash
# Using make (with all options)
make run-postgres \
  POSTGRES_HOST=localhost \
  POSTGRES_PORT=5432 \
  POSTGRES_USER=postgres \
  POSTGRES_PASSWORD=yourpassword \
  POSTGRES_DB=urlshortener \
  POSTGRES_SSLMODE=disable

# Or direct command with env vars
DB_TYPE=postgres \
  POSTGRES_HOST=localhost \
  POSTGRES_PASSWORD=yourpassword \
  ./url-shortener
```

### Generate Test Database (PostgreSQL)

```bash
# Using make
make dbgen-postgres \
  POSTGRES_HOST=localhost \
  POSTGRES_PASSWORD=yourpassword \
  DB_RECORDS=1000000

# Or direct command
./dbgen -type=postgres -count=1000000 \
  -pg-host=localhost \
  -pg-port=5432 \
  -pg-user=postgres \
  -pg-pass=yourpassword \
  -pg-db=urlshortener \
  -pg-ssl=disable
```

## API

### Health Check
```bash
curl http://localhost:3000/
```

### Create Short URL
```bash
curl -X POST http://localhost:3000/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/very/long/url"}'
```

Response:
```json
{
  "shortUrl": "http://localhost:3000/AQAAAA",
  "code": "AQAAAA"
}
```

### Redirect
```bash
curl -L http://localhost:3000/AQAAAA
# Redirects to original URL with 301 status
```

## Configuration

Environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `3000` | Server port |
| `BASE_URL` | `http://localhost:3000` | Base URL for generated short links |
| `DB_TYPE` | `sqlite` | Storage backend: `sqlite` or `postgres` |
| `DB_PATH` | `urls.db` | SQLite database file path |
| `POSTGRES_HOST` | `localhost` | PostgreSQL host |
| `POSTGRES_PORT` | `5432` | PostgreSQL port |
| `POSTGRES_USER` | `postgres` | PostgreSQL user |
| `POSTGRES_PASSWORD` | | PostgreSQL password |
| `POSTGRES_DB` | `urlshortener` | PostgreSQL database name |
| `POSTGRES_SSLMODE` | `disable` | PostgreSQL SSL mode |

## Performance Testing

### Load Test

```bash
# Run load test against running server
make loadtest

# Custom parameters
./loadtest -url=http://localhost:3000 -duration=60s -concurrency=100
```

### Database Generator

Generate a pre-filled database for scale testing:

```bash
# Generate 1 billion records (SQLite, default)
make dbgen DB_RECORDS=1000000000

# For PostgreSQL, see "PostgreSQL Setup" section above
```

**Sample results** (Intel Celeron N5105, HDD, 3B records):

```
=== URL Creation ===
RPS: 2,540 req/s
p99: 337ms

=== Redirect ===
RPS: 15,869 req/s
p99: 26ms
```

## Build Commands

```bash
make build          # Build the url-shortener binary
make run            # Build and run with SQLite
make run-postgres   # Build and run with PostgreSQL
make test           # Run tests
make clean          # Remove binaries and database files
make deps           # Download Go modules
```

## Project Structure

```
.
├── main.go              # Server setup, configuration, graceful shutdown
├── handlers.go          # HTTP handlers (routing, shorten, redirect)
├── storage.go           # Storage interface, ID encoding/decoding
├── storage_sqlite.go    # SQLite implementation
├── storage_postgres.go  # PostgreSQL implementation
├── cmd/
│   ├── loadtest/        # Concurrent load testing tool
│   └── dbgen/           # Bulk database generator
├── Makefile
└── CLAUDE.md            # Development guidance
```

## License

MIT
