# ADR 0003: Binary Storage Format and Tombstones

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

Both the WAL and SSTables must store arbitrary byte slices for keys and values (including spaces, quotes, newlines, or binary payloads) and must detect partial or corrupted writes caused by sudden crashes or power loss.

In addition, because SSTables are immutable, deleting a key cannot erase bytes from older on-disk files in place.

## Decision

1. **Binary Length-Prefixed Encoding:** All WAL records and SSTable entries use explicit big-endian binary encoding via `encoding/binary` rather than newline-delimited text or JSON.
2. **Integrity Checksums:** Every WAL record includes a `CRC32` (IEEE) checksum covering the record header and payload so recovery can detect torn writes and safely truncate trailing corruption.
3. **Tombstones for Deletes:** Deleting a key writes a record marked with a `RecordTypeDelete` flag (tombstone) into the WAL and MemTable. Readers treat a tombstone as key absence (`ErrKeyNotFound`) and stop searching older SSTables. Compaction removes tombstones physically only when no older SSTable can contain the key.

## Consequences

### Positive
- Binary-safe keys and values without escaping overhead.
- Deterministic byte offsets for SSTable sparse indexing and `ReadAt` lookups.
- Reliable crash recovery for partial tail writes in the WAL.

### Negative
- On-disk files are not human-readable without a dump/inspection utility.
- Tombstones consume space until full compaction reaches the oldest level.
