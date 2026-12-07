package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLSMPersistenceAndRecovery(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultOptions(dir)

	db, err := Open(opts)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if err := db.Put([]byte("user:1"), []byte("Henrique")); err != nil {
		t.Fatalf("Put user:1 failed: %v", err)
	}
	if err := db.Put([]byte("user:2"), []byte("Alice")); err != nil {
		t.Fatalf("Put user:2 failed: %v", err)
	}
	if err := db.Put([]byte("user:1"), []byte("Henrique Updated")); err != nil {
		t.Fatalf("overwrite user:1 failed: %v", err)
	}
	if err := db.Put([]byte("empty"), []byte{}); err != nil {
		t.Fatalf("Put empty value failed: %v", err)
	}
	if err := db.Delete([]byte("user:2")); err != nil {
		t.Fatalf("Delete user:2 failed: %v", err)
	}

	stats := db.Stats()
	if stats.ActiveMemTableBytes <= 0 || stats.TotalDiskBytes <= 0 {
		t.Fatalf("expected positive memory and disk stats, got %+v", stats)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reopen database and verify WAL replay restored exact state.
	reopened, err := Open(opts)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	got, err := reopened.Get([]byte("user:1"))
	if err != nil {
		t.Fatalf("Get user:1 failed: %v", err)
	}
	if !bytes.Equal(got, []byte("Henrique Updated")) {
		t.Fatalf("want %q, got %q", "Henrique Updated", got)
	}

	emptyVal, err := reopened.Get([]byte("empty"))
	if err != nil {
		t.Fatalf("Get empty failed: %v", err)
	}
	if len(emptyVal) != 0 {
		t.Fatalf("want empty value, got %q", emptyVal)
	}

	if _, err := reopened.Get([]byte("user:2")); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("expected deleted key user:2 to return ErrKeyNotFound, got %v", err)
	}
	if _, err := reopened.Get([]byte("never-existed")); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("expected missing key to return ErrKeyNotFound, got %v", err)
	}
}

func TestLSMRecoveryHandlesTornTailAndDetectsCorruption(t *testing.T) {
	t.Run("truncates torn tail write on reopen", func(t *testing.T) {
		dir := t.TempDir()
		opts := DefaultOptions(dir)
		opts.SyncWrites = false

		db, err := Open(opts)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if err := db.Put([]byte("k1"), []byte("committed")); err != nil {
			t.Fatalf("Put k1 failed: %v", err)
		}
		if err := db.Put([]byte("k2"), []byte("will-be-torn")); err != nil {
			t.Fatalf("Put k2 failed: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		walPath := filepath.Join(dir, initialWALFilename)
		info, err := os.Stat(walPath)
		if err != nil {
			t.Fatalf("Stat WAL failed: %v", err)
		}
		if err := os.Truncate(walPath, info.Size()-4); err != nil {
			t.Fatalf("Truncate WAL failed: %v", err)
		}

		reopened, err := Open(opts)
		if err != nil {
			t.Fatalf("reopen after torn tail failed: %v", err)
		}
		defer func() { _ = reopened.Close() }()

		val, err := reopened.Get([]byte("k1"))
		if err != nil || string(val) != "committed" {
			t.Fatalf("expected k1=committed, got (%q, %v)", val, err)
		}
		if _, err := reopened.Get([]byte("k2")); !errors.Is(err, ErrKeyNotFound) {
			t.Fatalf("expected torn k2 to be absent, got %v", err)
		}
	})

	t.Run("returns ErrCorruptedRecord on WAL bit flip", func(t *testing.T) {
		dir := t.TempDir()
		opts := DefaultOptions(dir)
		opts.SyncWrites = false

		db, err := Open(opts)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if err := db.Put([]byte("k1"), []byte("integrity-check")); err != nil {
			t.Fatalf("Put failed: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		walPath := filepath.Join(dir, initialWALFilename)
		raw, err := os.ReadFile(walPath)
		if err != nil {
			t.Fatalf("ReadFile failed: %v", err)
		}
		raw[len(raw)-2] ^= 0x80
		if err := os.WriteFile(walPath, raw, 0o644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}

		if _, err := Open(opts); !errors.Is(err, ErrCorruptedRecord) {
			t.Fatalf("expected ErrCorruptedRecord on bit flip, got %v", err)
		}
	})
}

func TestLSMScan(t *testing.T) {
	opts := DefaultOptions(t.TempDir())
	opts.SyncWrites = false

	db, err := Open(opts)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	for i := 0; i < 10; i++ {
		k := []byte(fmt.Sprintf("item:%02d", i))
		v := []byte(fmt.Sprintf("val:%02d", i))
		if err := db.Put(k, v); err != nil {
			t.Fatalf("Put %s failed: %v", k, err)
		}
	}
	if err := db.Delete([]byte("item:04")); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := db.Put([]byte("item:05"), []byte("val:05-updated")); err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}

	// Bounded range [item:03, item:06] should skip deleted item:04 and return updated item:05.
	entries, err := db.Scan([]byte("item:03"), []byte("item:06"))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	wantKeys := []string{"item:03", "item:05", "item:06"}
	if len(entries) != len(wantKeys) {
		t.Fatalf("expected %d entries, got %d (%+v)", len(wantKeys), len(entries), entries)
	}
	for i, wk := range wantKeys {
		if string(entries[i].Key) != wk {
			t.Fatalf("entry %d: want key %q, got %q", i, wk, entries[i].Key)
		}
	}
	if string(entries[1].Value) != "val:05-updated" {
		t.Fatalf("want updated value for item:05, got %q", entries[1].Value)
	}

	// Unbounded full scan.
	all, err := db.Scan(nil, nil)
	if err != nil {
		t.Fatalf("full Scan failed: %v", err)
	}
	if len(all) != 9 {
		t.Fatalf("expected 9 live entries, got %d", len(all))
	}

	// Inverted range returns empty.
	empty, err := db.Scan([]byte("item:08"), []byte("item:02"))
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty result for inverted range, got (%d, %v)", len(empty), err)
	}
}

func TestLSMErrorsAndConcurrency(t *testing.T) {
	opts := DefaultOptions(t.TempDir())
	opts.SyncWrites = false

	db, err := Open(opts)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if err := db.Put(nil, []byte("v")); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("expected ErrEmptyKey on Put, got %v", err)
	}
	if _, err := db.Get([]byte{}); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("expected ErrEmptyKey on Get, got %v", err)
	}
	if err := db.Delete(nil); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("expected ErrEmptyKey on Delete, got %v", err)
	}

	// Concurrent reads and writes to verify race safety under -race.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				k := []byte(fmt.Sprintf("g:%d:%03d", id, i))
				v := []byte(fmt.Sprintf("v:%d:%03d", id, i))
				if err := db.Put(k, v); err != nil {
					t.Errorf("concurrent Put failed: %v", err)
					return
				}
				if got, err := db.Get(k); err != nil || !bytes.Equal(got, v) {
					t.Errorf("concurrent Get(%s) got (%q, %v)", k, got, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	// Idempotent close.
	if err := db.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}

	if err := db.Put([]byte("k"), []byte("v")); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed after Close, got %v", err)
	}
	if _, err := db.Get([]byte("k")); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on Get after Close, got %v", err)
	}
	if err := db.Delete([]byte("k")); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on Delete after Close, got %v", err)
	}
	if _, err := db.Scan(nil, nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on Scan after Close, got %v", err)
	}
}
