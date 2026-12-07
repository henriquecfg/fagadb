package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"fagadb/internal/memtable"
	"fagadb/internal/wal"
)

const initialWALFilename = "000001.wal"

// LSM is the persistent LSM-Tree storage engine.
// Phase 1 backs all live data with a sorted Skip List MemTable and a CRC32-protected binary WAL.
type LSM struct {
	mu     sync.RWMutex
	opts   Options
	mem    memtable.MemTable
	wal    *wal.FileWAL
	closed bool
}

// Compile-time check that *LSM implements DB.
var _ DB = (*LSM)(nil)

// Open initializes or recovers an LSM storage engine rooted at opts.DataDir.
func Open(opts Options) (*LSM, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(opts.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("engine: create data dir %q: %w", opts.DataDir, err)
	}

	walPath := filepath.Join(opts.DataDir, initialWALFilename)
	logFile, err := wal.Open(walPath, opts.SyncWrites)
	if err != nil {
		return nil, fmt.Errorf("engine: open wal: %w", err)
	}

	mt := memtable.NewSkipList()
	err = logFile.Replay(func(rec wal.Record) error {
		switch rec.Type {
		case wal.RecordTypePut:
			mt.Put(rec.Key, rec.Value)
		case wal.RecordTypeDelete:
			mt.Delete(rec.Key)
		default:
			return fmt.Errorf("%w: unknown wal record type %d", ErrCorruptedRecord, rec.Type)
		}
		return nil
	})
	if err != nil {
		_ = logFile.Close()
		if errors.Is(err, wal.ErrCorruptedRecord) {
			return nil, fmt.Errorf("%w: %v", ErrCorruptedRecord, err)
		}
		return nil, fmt.Errorf("engine: replay wal: %w", err)
	}

	return &LSM{
		opts: opts,
		mem:  mt,
		wal:  logFile,
	}, nil
}

// Put durably appends a key-value mutation to the WAL and updates the active MemTable.
func (l *LSM) Put(key, value []byte) error {
	if len(key) == 0 {
		return ErrEmptyKey
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return ErrClosed
	}

	if err := l.wal.Append(wal.Record{
		Type:  wal.RecordTypePut,
		Key:   key,
		Value: value,
	}); err != nil {
		return fmt.Errorf("engine: wal append put: %w", err)
	}

	l.mem.Put(key, value)
	return nil
}

// Get retrieves the latest value for key, returning ErrKeyNotFound if absent or deleted.
func (l *LSM) Get(key []byte) ([]byte, error) {
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return nil, ErrClosed
	}

	val, deleted, found := l.mem.Get(key)
	if !found || deleted {
		return nil, ErrKeyNotFound
	}
	return val, nil
}

// Delete appends a tombstone record to the WAL and marks key deleted in the active MemTable.
func (l *LSM) Delete(key []byte) error {
	if len(key) == 0 {
		return ErrEmptyKey
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return ErrClosed
	}

	if err := l.wal.Append(wal.Record{
		Type: wal.RecordTypeDelete,
		Key:  key,
	}); err != nil {
		return fmt.Errorf("engine: wal append delete: %w", err)
	}

	l.mem.Delete(key)
	return nil
}

// Scan returns live (non-deleted) entries within [startKey, endKey] in ascending key order.
// An empty startKey begins from the first key; an empty endKey scans through the last key.
func (l *LSM) Scan(startKey, endKey []byte) ([]Entry, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return nil, ErrClosed
	}

	if len(startKey) > 0 && len(endKey) > 0 && bytes.Compare(startKey, endKey) > 0 {
		return nil, nil
	}

	it := l.mem.Iterator()
	var ok bool
	if len(startKey) > 0 {
		ok = it.Seek(startKey)
	} else {
		ok = it.Next()
	}

	var results []Entry
	for ; ok; ok = it.Next() {
		e := it.Entry()
		if len(endKey) > 0 && bytes.Compare(e.Key, endKey) > 0 {
			break
		}
		if e.Deleted {
			continue
		}
		results = append(results, Entry{
			Key:   e.Key,
			Value: e.Value,
		})
	}

	return results, nil
}

// Compact is a no-op in Phase 1 because on-disk SSTables are introduced in Phase 2/4.
func (l *LSM) Compact() error {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return ErrClosed
	}
	return nil
}

// Stats returns a point-in-time snapshot of engine metrics.
func (l *LSM) Stats() Stats {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return Stats{}
	}
	return Stats{
		ActiveMemTableBytes: l.mem.ApproximateSize(),
		TotalDiskBytes:      l.wal.Size(),
	}
}

// Close flushes and closes the underlying WAL cleanly. Calling Close more than once is a no-op.
func (l *LSM) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return nil
	}
	l.closed = true

	if err := l.wal.Close(); err != nil {
		return fmt.Errorf("engine: close wal: %w", err)
	}
	return nil
}
