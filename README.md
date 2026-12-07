# FagaDB

FagaDB is a persistent key-value database built from scratch in Go with a custom **LSM-Tree** (*Log-Structured Merge-Tree*) storage engine, TCP server, and interactive CLI — using **only the Go standard library**.

## Goals

- Build a real, crash-safe persistent storage engine from first principles.
- Avoid third-party runtime dependencies completely (Go stdlib only).
- Provide a Redis-like interactive CLI and TCP server (`SET`, `GET`, `DEL`, `SCAN`, `STATS`, `COMPACT`).
- Document major technical trade-offs through [Architecture Decision Records (ADRs)](docs/adr/README.md).

## Architecture Overview

```text
                    [ faga-cli ]
                         | (TCP / RESP)
                         v
             [ TCP Server + Parser ]
                         |
                         v
+--------------------------------------------------------+
|                    Storage Engine                      |
|                                                        |
|  WRITE ──> [ 1. WAL (append-only, CRC32) ]             |
|      └───> [ 2. Active MemTable (RAM, sorted) ]        |
|                       | (threshold reached)            |
|                       v                                |
|            [ Immutable MemTable (RAM, read-only) ]     |
|                       | (background flush)             |
|                       v                                |
|  Disk:     [ SSTable L0 ] -> [ SSTable L0 ]            |
|                       | (background compaction)        |
|                       v                                |
|            [ SSTable L1 ] -> [ SSTable L2 ]            |
|                                                        |
|  Metadata: [ MANIFEST (atomic SSTable catalog) ]       |
+--------------------------------------------------------+
```

### Write Path
1. Append the mutation (`Put` or `Delete` tombstone) to the binary Write-Ahead Log (WAL).
2. Insert the entry into the in-memory sorted MemTable.
3. When the MemTable exceeds the configured size threshold, freeze it as immutable, rotate the WAL, and flush the immutable MemTable sequentially to an immutable SSTable on disk.

### Read Path
1. Query the active MemTable.
2. Query the immutable MemTable (if a flush is in progress).
3. Query SSTables from newest to oldest using Bloom filters (to skip misses) and in-memory sparse indexes with positional reads (`ReadAt`).
4. Stop at the first match (returning the value or `ErrKeyNotFound` if a tombstone is encountered).

## Project Structure

```text
fagadb/
├── cmd/
│   ├── fagadb/         # Database server entrypoint
│   └── faga-cli/       # Interactive command-line client
├── docs/
│   └── adr/            # Public Architecture Decision Records
├── internal/
│   ├── engine/         # Core DB contracts, options, errors, and LSM coordinator
│   ├── memtable/       # In-memory sorted table contracts and Skip List implementation
│   ├── protocol/       # Wire protocol parser and encoder
│   ├── server/         # Concurrent TCP server
│   ├── sstable/        # Immutable disk table reader/writer, sparse index, bloom filter
│   └── wal/            # Binary Write-Ahead Log with CRC32 integrity checks
├── Makefile
├── go.mod
└── README.md
```

## Quick Start

Requires Go 1.24+ (tested with Go 1.27).

```bash
# Build server and CLI binaries into ./bin/
make build

# Run unit tests
make test

# Run tests with the race detector enabled
make test-race

# Run static analysis
make vet
```

## Architecture Decision Records

Key architectural choices are tracked in [`docs/adr/`](docs/adr/README.md):

- [ADR 0001: Use Go Standard Library Only](docs/adr/0001-use-go-standard-library-only.md)
- [ADR 0002: LSM-Tree Storage Engine Architecture](docs/adr/0002-lsm-tree-storage-engine.md)
- [ADR 0003: Binary Storage Format and Tombstones](docs/adr/0003-binary-storage-format-and-tombstones.md)
- [ADR 0004: RESP Wire Protocol over TCP](docs/adr/0004-resp-wire-protocol-over-tcp.md)

## Status

Currently at **Phase 1 (MemTable & Write-Ahead Log)**: Skip List MemTable, CRC32-protected binary WAL with torn-tail crash recovery, and initial LSM engine (`Put`, `Get`, `Delete`, `Scan`) are implemented and tested.
