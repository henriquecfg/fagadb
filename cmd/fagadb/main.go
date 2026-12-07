package main

import (
	"flag"
	"fmt"
	"os"

	"fagadb/internal/engine"
	"fagadb/internal/server"
)

func main() {
	addr := flag.String("addr", server.DefaultAddr, "TCP listen address")
	dataDir := flag.String("data-dir", "./data", "directory for WAL, SSTables, and MANIFEST files")
	memTableMB := flag.Int64("memtable-mb", 4, "MemTable flush threshold in MiB")
	syncWrites := flag.Bool("sync-writes", true, "call fsync on every WAL append")
	flag.Parse()

	opts := engine.DefaultOptions(*dataDir)
	opts.MemTableMaxBytes = *memTableMB * 1024 * 1024
	opts.SyncWrites = *syncWrites

	db, err := engine.Open(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open storage engine: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "failed to close storage engine: %v\n", closeErr)
		}
	}()

	stats := db.Stats()
	fmt.Printf(
		"fagadb engine ready (phase 1): addr=%s data-dir=%s memtable-bytes=%d wal-bytes=%d sync-writes=%t\n",
		*addr,
		opts.DataDir,
		stats.ActiveMemTableBytes,
		stats.TotalDiskBytes,
		opts.SyncWrites,
	)
	fmt.Println("TCP server listener will be wired in Phase 6.")
}
