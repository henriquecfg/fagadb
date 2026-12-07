package engine

// Entry represents a key-value pair stored in or returned by the storage engine.
type Entry struct {
	Key     []byte
	Value   []byte
	Deleted bool
}

// Stats holds runtime observability metrics for the storage engine.
type Stats struct {
	ActiveMemTableBytes    int64
	ImmutableMemTableBytes int64
	SSTableCount           int
	TotalDiskBytes         int64
	BloomFilterHits        uint64
	BloomFilterMisses      uint64
}

// Iterator iterates over entries in ascending lexicographical key order.
type Iterator interface {
	// Next advances the iterator to the next entry and returns true if one is available.
	Next() bool

	// Seek positions the iterator at the first entry with key >= target.
	Seek(target []byte) bool

	// Entry returns the current entry. Valid only after Next or Seek returns true.
	Entry() Entry

	// Err returns any error encountered during iteration.
	Err() error

	// Close releases resources held by the iterator.
	Close() error
}

// DB defines the core storage engine contract implemented by the LSM-Tree engine.
type DB interface {
	// Put inserts or updates the value associated with key.
	Put(key, value []byte) error

	// Get retrieves the value for key, or returns ErrKeyNotFound if absent or deleted.
	Get(key []byte) ([]byte, error)

	// Delete marks key as deleted by writing a tombstone.
	Delete(key []byte) error

	// Scan returns live entries whose keys lie within [startKey, endKey] in sorted order.
	// An empty startKey starts from the smallest key; an empty endKey scans through the largest key.
	Scan(startKey, endKey []byte) ([]Entry, error)

	// Compact triggers a manual compaction of on-disk SSTables.
	Compact() error

	// Stats returns a point-in-time snapshot of engine metrics.
	Stats() Stats

	// Close flushes pending work cleanly and releases all file descriptors and background workers.
	Close() error
}
