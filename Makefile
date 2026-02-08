.PHONY: build run run-postgres clean test loadtest build-loadtest build-dbgen dbgen dbgen-postgres deps

BINARY_NAME=url-shortener
PORT?=3000
BASE_URL?=http://localhost:$(PORT)
DB_RECORDS?=1000000000

# PostgreSQL configuration (for run-postgres and dbgen-postgres)
POSTGRES_HOST?=localhost
POSTGRES_PORT?=5432
POSTGRES_USER?=postgres
POSTGRES_PASSWORD?=
POSTGRES_DB?=urlshortener
POSTGRES_SSLMODE?=disable

build:
	go build -o $(BINARY_NAME) .

# Run with SQLite (default)
run: build
	PORT=$(PORT) BASE_URL=$(BASE_URL) DB_TYPE=sqlite ./$(BINARY_NAME)

# Run with PostgreSQL
run-postgres: build
	PORT=$(PORT) BASE_URL=$(BASE_URL) DB_TYPE=postgres \
		POSTGRES_HOST=$(POSTGRES_HOST) POSTGRES_PORT=$(POSTGRES_PORT) \
		POSTGRES_USER=$(POSTGRES_USER) POSTGRES_PASSWORD=$(POSTGRES_PASSWORD) \
		POSTGRES_DB=$(POSTGRES_DB) POSTGRES_SSLMODE=$(POSTGRES_SSLMODE) \
		./$(BINARY_NAME)

clean:
	rm -f $(BINARY_NAME) urls.db urls.db-wal urls.db-shm loadtest dbgen

test:
	go test -v ./...

build-loadtest:
	go build -o loadtest ./cmd/loadtest

loadtest: build-loadtest
	./loadtest -url=$(BASE_URL) -duration=10s -concurrency=50

build-dbgen:
	go build -o dbgen ./cmd/dbgen

# Generate SQLite database (default)
dbgen: build-dbgen
	./dbgen -type=sqlite -count=$(DB_RECORDS)

# Generate PostgreSQL database
dbgen-postgres: build-dbgen
	./dbgen -type=postgres -count=$(DB_RECORDS) \
		-pg-host=$(POSTGRES_HOST) -pg-port=$(POSTGRES_PORT) \
		-pg-user=$(POSTGRES_USER) -pg-pass=$(POSTGRES_PASSWORD) \
		-pg-db=$(POSTGRES_DB) -pg-ssl=$(POSTGRES_SSLMODE)

deps:
	go mod download
	go mod tidy
