# ADR 0001: Use Go Standard Library Only

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

FagaDB is a learning-oriented, systems-level persistent key-value database written in Go. Many Go projects rely on third-party packages for networking, CLI parsing, serialization, data structures, or testing assertions.

## Decision

FagaDB will use **zero external dependencies** — only the Go standard library (`net`, `os`, `io`, `bufio`, `encoding/binary`, `hash/crc32`, `hash/fnv`, `container/heap`, `sync`, `sync/atomic`, `flag`, `testing`, etc.).

## Consequences

### Positive
- Full understanding and ownership of every layer: storage layout, hashing, indexing, networking, and protocol parsing.
- Trivial builds, instant compilation, and zero supply-chain or dependency-upgrade overhead.
- Forces clean interfaces and idiomatic Go design.

### Negative
- Some utilities (e.g., Skip List, Bloom Filter, RESP parser, CLI line editing) must be implemented manually rather than imported.
- Test assertions are slightly more verbose using standard `testing.T`.
