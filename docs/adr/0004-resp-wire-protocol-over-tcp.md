# ADR 0004: RESP Wire Protocol over TCP

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

Clients (`faga-cli` and potentially external tools) communicate with the `fagadb` server over TCP. A naive whitespace-split text protocol breaks easily when values contain spaces, quotes, or embedded newlines, and requires ad-hoc escaping rules.

## Decision

FagaDB adopts a subset of **RESP2** (*Redis Serialization Protocol v2*) over TCP:
- Commands are sent as RESP Arrays of Bulk Strings (e.g., `*3\r\n$3\r\nSET\r\n$6\r\nuser:1\r\n$8\r\nHenrique\r\n`).
- Responses use standard RESP types: Simple Strings (`+OK\r\n`), Errors (`-ERR ...\r\n`), Integers (`:1\r\n`), Bulk Strings (`$8\r\nHenrique\r\n` or `$-1\r\n` for nil), and Arrays (`*N\r\n...` for `SCAN`).
- Initial command set: `PING`, `SET`, `GET`, `DEL`, `SCAN`, `STATS`, `COMPACT`.

## Consequences

### Positive
- Binary-safe framing with length prefixes — handles arbitrary values cleanly.
- Small, straightforward state machine to implement in Go using `bufio.Reader` and `bufio.Writer`.
- Compatible with existing tooling (such as `redis-cli`) for debugging and benchmarking alongside our custom `faga-cli`.

### Negative
- Slightly more work on the CLI side to tokenize human input (like `SET user:1 "Henrique Silva"`) into RESP arrays before sending over TCP.
