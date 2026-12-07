# ADR 0002: LSM-Tree Storage Engine Architecture

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

A persistent key-value storage engine typically chooses between two primary on-disk paradigms:
1. **In-place update trees (B-Tree / B+Tree):** Strong read performance and simple point updates, but random disk I/O on writes and complex page latching, crash recovery, and fragmentation management.
2. **Log-Structured Merge-Tree (LSM-Tree):** Converts random writes into sequential append-only I/O by buffering writes in memory and flushing immutable sorted files to disk.

## Decision

FagaDB implements an **LSM-Tree** storage engine composed of:
- **Write-Ahead Log (WAL):** Sequential append-only log on disk for crash durability.
- **MemTable:** In-memory sorted structure (Skip List) serving recent writes and reads, paired with an immutable MemTable during background flushes.
- **SSTables (Sorted String Tables):** Immutable on-disk sorted files with sparse indexes and Bloom filters.
- **MANIFEST:** Atomic metadata catalog tracking active SSTables across restarts and compactions.
- **Background Compaction:** Starts with Size-Tiered Compaction using a K-Way Merge iterator (`container/heap`), with room to evolve into Leveled Compaction later.

## Consequences

### Positive
- High write throughput via sequential disk I/O.
- Immutable SSTables simplify concurrency (lock-free positional reads via `os.File.ReadAt`) and crash recovery.
- Natural support for ordered range scans (`SCAN`).

### Negative
- Read amplification: lookups may need to inspect multiple SSTables unless mitigated by Bloom filters and compaction.
- Space and write amplification: obsolete values and tombstones occupy disk space until compacted.
- Requires careful atomic state transitions (MANIFEST + reference counting) so compaction does not disrupt concurrent readers.
